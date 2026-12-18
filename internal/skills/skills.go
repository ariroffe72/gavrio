// Package skills manages the central skill store (~/.gavrio/skills): moving
// skills in from Claude's global and repo skill folders, and copying chosen
// skills back into a repo for the length of one session.
package skills

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"time"

	"gopkg.in/yaml.v3"

	"github.com/ariroffe72/gavrio/internal/paths"
)

// InjectedMarker is written into every skill folder gavrio copies into a repo.
// It lists the sessions using that copy, one per line, so gavrio never moves
// or deletes a skill it did not put there.
const InjectedMarker = ".gavrio-injected"

// Skill is one skill in the store.
type Skill struct {
	Name        string // folder name in the store (unique)
	Title       string // `name` from SKILL.md frontmatter
	Description string
	Dir         string
	// Plugin is the Claude Code plugin the skill ships with ("" for store
	// skills). Plugin skills stay in the plugin; Name is how the agent calls
	// them, e.g. "vercel:ai-gateway".
	Plugin string
	// Repo is the repo skill folder a kept skill lives in ("" otherwise).
	// Kept skills are tracked by git, so they stay in the repo and are
	// indexed in place.
	Repo string
}

// EmbedText is what gets embedded for search.
func (s Skill) EmbedText() string {
	t := s.Title
	if t == "" {
		t = s.Name
	}
	return t + ": " + s.Description
}

// Frontmatter is the part of a SKILL.md's YAML frontmatter gavrio reads.
type Frontmatter struct {
	Name        string `yaml:"name"`
	Description string `yaml:"description"`
	// NoModel is set for skills only the user can invoke; Claude Code keeps
	// them out of the agent's skill listing.
	NoModel bool `yaml:"disable-model-invocation"`
}

// ParseFrontmatter reads the YAML frontmatter of a SKILL.md. A file without
// frontmatter gives an empty Frontmatter and no error.
func ParseFrontmatter(path string) (Frontmatter, error) {
	var fm Frontmatter
	b, err := os.ReadFile(path)
	if err != nil {
		return fm, err
	}
	b = bytes.TrimPrefix(b, []byte("\xef\xbb\xbf"))
	b = bytes.ReplaceAll(b, []byte("\r\n"), []byte("\n"))
	if !bytes.HasPrefix(b, []byte("---\n")) {
		return fm, nil
	}
	rest := b[4:]
	end := bytes.Index(rest, []byte("\n---"))
	if end < 0 {
		return fm, nil
	}
	if err := yaml.Unmarshal(rest[:end], &fm); err != nil {
		return Frontmatter{}, fmt.Errorf("%s: %w", path, err)
	}
	fm.Name, fm.Description = strings.TrimSpace(fm.Name), strings.TrimSpace(fm.Description)
	return fm, nil
}

// ParseSkillFile reads the name and description from a SKILL.md.
func ParseSkillFile(path string) (title, description string, err error) {
	fm, err := ParseFrontmatter(path)
	return fm.Name, fm.Description, err
}

func isSkillDir(dir string) bool {
	_, err := os.Stat(filepath.Join(dir, "SKILL.md"))
	return err == nil
}

// IsInjected reports whether dir is a copy gavrio placed in a repo.
func IsInjected(dir string) bool {
	_, err := os.Stat(filepath.Join(dir, InjectedMarker))
	return err == nil
}

// List returns every skill in the store, sorted by name.
func List() ([]Skill, error) {
	entries, err := os.ReadDir(paths.Skills())
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var out []Skill
	for _, e := range entries {
		dir := filepath.Join(paths.Skills(), e.Name())
		// Stat follows symlinks: skill installers often link skills in
		// from a shared folder (e.g. ~/.agents/skills).
		if info, err := os.Stat(dir); err != nil || !info.IsDir() {
			continue
		}
		if !isSkillDir(dir) {
			continue
		}
		title, desc, err := ParseSkillFile(filepath.Join(dir, "SKILL.md"))
		if err != nil {
			continue
		}
		out = append(out, Skill{Name: e.Name(), Title: title, Description: desc, Dir: dir})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, nil
}

// Get returns one skill from the store by folder name.
func Get(name string) (Skill, error) {
	dir := filepath.Join(paths.Skills(), name)
	title, desc, err := ParseSkillFile(filepath.Join(dir, "SKILL.md"))
	if err != nil {
		return Skill{}, err
	}
	return Skill{Name: name, Title: title, Description: desc, Dir: dir}, nil
}

// ---- manifest: where each stored skill came from ----

// ManifestEntry records the original location of a stored skill.
type ManifestEntry struct {
	Origin  string    `json:"origin"`
	MovedAt time.Time `json:"moved_at"`
	// Link is the folder Origin pointed to when it was a symlink or junction.
	// Restore recreates the link instead of leaving a copy at Origin.
	Link string `json:"link,omitempty"`
	// LinkChecked is set by versions that record Link; entries without it
	// may have been links that were not recorded.
	LinkChecked bool `json:"link_checked,omitempty"`
	// Aliases are other paths that were links to Origin, e.g. a
	// ~/.claude/skills entry linking into ~/.agents/skills. The skill is
	// stored once; restore recreates each alias as a link to Origin.
	Aliases []string `json:"aliases,omitempty"`
	// Copies are other paths that held an identical copy of the skill (the
	// same skill pack installed for two agents). The skill is stored once;
	// restore puts a copy back at each.
	Copies []string `json:"copies,omitempty"`
}

func loadManifest() map[string]ManifestEntry {
	m := map[string]ManifestEntry{}
	if b, err := os.ReadFile(paths.Manifest()); err == nil {
		_ = json.Unmarshal(b, &m)
	}
	return m
}

// Manifest returns where each stored skill was moved from, by store name.
func Manifest() map[string]ManifestEntry { return loadManifest() }

func saveManifest(m map[string]ManifestEntry) error {
	b, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return err
	}
	return WriteFileAtomic(paths.Manifest(), b)
}

// MoveResult reports one skill moved into the store.
type MoveResult struct {
	From, To string
}

// MoveIntoStore moves every skill folder under srcRoot into ~/.gavrio/skills.
// Folders gavrio itself injected, and folders git tracks, are skipped. A name clash with a skill from
// a different origin gets a short origin-hash suffix; a skill moved again from
// the same origin replaces the stored copy.
func MoveIntoStore(srcRoot string) ([]MoveResult, error) {
	entries, err := os.ReadDir(srcRoot)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(paths.Skills(), 0o755); err != nil {
		return nil, err
	}
	manifest := loadManifest()
	tracked := TrackedSkills(srcRoot)
	var moved []MoveResult
	var errs []error
	for _, e := range entries {
		if tracked[e.Name()] {
			continue // committed: it stays where teammates expect it
		}
		src := filepath.Join(srcRoot, e.Name())
		// A link to a skill gavrio already stored (from another agent's
		// folder) is dropped and recorded as an alias of that skill.
		if t := linkTarget(src); t != "" {
			if n, ok := storedOrigin(manifest, t); ok {
				if _, err := os.Stat(t); errors.Is(err, os.ErrNotExist) {
					if err := os.Remove(src); err != nil {
						errs = append(errs, err)
						continue
					}
					m := manifest[n]
					m.Aliases = appendPath(m.Aliases, src)
					manifest[n] = m
					moved = append(moved, MoveResult{From: src, To: filepath.Join(paths.Skills(), n)})
					continue
				}
			}
		}
		info, err := os.Stat(src) // follows symlinks
		if err != nil || !info.IsDir() || !isSkillDir(src) || IsInjected(src) {
			continue
		}
		// The real folder behind a link gavrio already stored: store the
		// folder under that name and keep the link's place as an alias.
		if n, ok := storedLink(manifest, src); ok {
			dst := filepath.Join(paths.Skills(), n)
			done, err := adoptLinkTarget(src, dst)
			if err != nil {
				errs = append(errs, fmt.Errorf("move %s: %w", src, err))
				continue
			}
			if done {
				m := manifest[n]
				m.Aliases = appendPath(m.Aliases, m.Origin)
				m.Origin, m.Link, m.LinkChecked, m.MovedAt = src, "", true, time.Now().UTC()
				manifest[n] = m
				moved = append(moved, MoveResult{From: src, To: dst})
				continue
			}
		}
		name := e.Name()
		// The same skill, byte for byte, already stored from elsewhere (one
		// skill pack installed for two agents): keep one, remember this place.
		if prev, known := manifest[name]; known && !samePath(prev.Origin, src) && !isLink(src) {
			if same, err := sameTree(filepath.Join(paths.Skills(), name), src); err == nil && same {
				if err := os.RemoveAll(src); err != nil {
					errs = append(errs, err)
					continue
				}
				prev.Copies = appendPath(prev.Copies, src)
				manifest[name] = prev
				moved = append(moved, MoveResult{From: src, To: filepath.Join(paths.Skills(), name)})
				continue
			}
		}
		if prev, known := manifest[name]; known && !samePath(prev.Origin, src) {
			name = name + "-" + shortHash(src)
		} else if !known {
			if _, err := os.Stat(filepath.Join(paths.Skills(), name)); err == nil {
				name = name + "-" + shortHash(src)
			}
		}
		dst := filepath.Join(paths.Skills(), name)
		if err := os.RemoveAll(dst); err != nil {
			errs = append(errs, err)
			continue
		}
		link := linkTarget(src)
		if err := moveDir(src, dst); err != nil {
			errs = append(errs, fmt.Errorf("move %s: %w", src, err))
			continue
		}
		manifest[name] = ManifestEntry{Origin: src, MovedAt: time.Now().UTC(), Link: link, LinkChecked: true}
		moved = append(moved, MoveResult{From: src, To: dst})
	}
	if len(moved) > 0 {
		if err := saveManifest(manifest); err != nil {
			errs = append(errs, err)
		}
	}
	return moved, errors.Join(errs...)
}

// storedOrigin finds the stored skill moved in from path.
func storedOrigin(m map[string]ManifestEntry, path string) (string, bool) {
	for n, e := range m {
		if samePath(e.Origin, path) {
			return n, true
		}
	}
	return "", false
}

// storedLink finds the stored skill whose origin was a link to path: from
// the manifest, or from the store entry itself still being that link (older
// gavrio versions moved links without recording where they pointed).
func storedLink(m map[string]ManifestEntry, path string) (string, bool) {
	for n, e := range m {
		if e.Link != "" && samePath(e.Link, path) {
			return n, true
		}
		if t := linkTarget(filepath.Join(paths.Skills(), n)); t != "" && samePath(t, path) {
			return n, true
		}
	}
	return "", false
}

// MergeLinkedDuplicates repairs a store where a skill was stored twice: once
// as a link (moved from e.g. ~/.claude/skills) whose target is gone, and once
// as the folder it pointed to (moved later from e.g. ~/.agents/skills, under
// a suffixed name). The folder takes the link's name and the link's origin
// becomes an alias, as if the folder had been adopted in the first place.
func MergeLinkedDuplicates() ([]MoveResult, error) {
	manifest := loadManifest()
	var merged []MoveResult
	var errs []error
	for n := range manifest {
		store := filepath.Join(paths.Skills(), n)
		t := linkTarget(store)
		if t == "" {
			continue
		}
		if _, err := os.Stat(t); err == nil {
			continue // link still works
		}
		dup, ok := storedOrigin(manifest, t)
		if !ok || dup == n {
			continue
		}
		dupDir := filepath.Join(paths.Skills(), dup)
		if info, err := os.Stat(dupDir); err != nil || !info.IsDir() {
			continue
		}
		if err := os.Remove(store); err != nil {
			errs = append(errs, err)
			continue
		}
		if err := moveDir(dupDir, store); err != nil {
			errs = append(errs, fmt.Errorf("merge %s into %s: %w", dup, n, err))
			continue
		}
		link, real := manifest[n], manifest[dup]
		real.Aliases = appendPath(real.Aliases, link.Origin)
		for _, a := range link.Aliases {
			real.Aliases = appendPath(real.Aliases, a)
		}
		manifest[n] = real
		delete(manifest, dup)
		merged = append(merged, MoveResult{From: dupDir, To: store})
	}
	if len(merged) > 0 {
		if err := saveManifest(manifest); err != nil {
			errs = append(errs, err)
		}
	}
	return merged, errors.Join(errs...)
}

// MergeIdenticalCopies folds store entries that an older gavrio kept twice
// under a suffixed name (name-1a2b3c) although they match the unsuffixed
// skill byte for byte. The suffixed one's origin becomes a copy of the other.
func MergeIdenticalCopies() ([]MoveResult, error) {
	manifest := loadManifest()
	var merged []MoveResult
	var errs []error
	for n, dup := range manifest {
		base := filepath.Base(dup.Origin)
		if n == base || n != base+"-"+shortHash(dup.Origin) || dup.Link != "" {
			continue
		}
		keep, ok := manifest[base]
		if !ok {
			continue
		}
		dupDir, keepDir := filepath.Join(paths.Skills(), n), filepath.Join(paths.Skills(), base)
		if isLink(dupDir) || isLink(keepDir) {
			continue
		}
		if same, err := sameTree(keepDir, dupDir); err != nil || !same {
			continue
		}
		if err := os.RemoveAll(dupDir); err != nil {
			errs = append(errs, err)
			continue
		}
		keep.Copies = appendPath(keep.Copies, dup.Origin)
		for _, p := range append(dup.Copies, dup.Aliases...) {
			keep.Copies = appendPath(keep.Copies, p)
		}
		manifest[base] = keep
		delete(manifest, n)
		merged = append(merged, MoveResult{From: dupDir, To: keepDir})
	}
	if len(merged) > 0 {
		if err := saveManifest(manifest); err != nil {
			errs = append(errs, err)
		}
	}
	return merged, errors.Join(errs...)
}

// adoptLinkTarget replaces the store entry dst, which stands for a link to
// src, with src itself. If dst is the link, src moves into its place. If dst
// is a copy of src, src is removed. If dst differs from src, nothing happens
// and it reports false, so src is stored on its own.
func adoptLinkTarget(src, dst string) (bool, error) {
	if isLink(dst) {
		if err := os.Remove(dst); err != nil {
			return false, err
		}
		return true, moveDir(src, dst)
	}
	same, err := sameTree(dst, src)
	if err != nil || !same {
		return false, nil
	}
	return true, os.RemoveAll(src)
}

// pruneEmpty removes a repo skills folder gavrio left empty, then its parent
// (.claude or .agents) if that is empty too.
func pruneEmpty(skillsDir string) {
	for _, d := range []string{skillsDir, filepath.Dir(skillsDir)} {
		ents, err := os.ReadDir(d)
		if err != nil || len(ents) > 0 || os.Remove(d) != nil {
			return
		}
	}
}

func appendPath(list []string, p string) []string {
	for _, q := range list {
		if samePath(q, p) {
			return list
		}
	}
	return append(list, p)
}

// Inject copies a store skill into repoDir/.claude/skills for a session and
// records the session in the copy's marker file. If a real (non-gavrio) skill
// with that folder name is already there, it is left alone and "" is returned.
func Inject(s Skill, repoDir, sessionID string) (string, error) {
	return InjectInto(s, paths.RepoSkills(repoDir), sessionID)
}

// InjectInto is Inject with the target skills folder given directly, for
// agents that read repo skills from somewhere other than .claude/skills.
// The copy carries a .gitignore, so git never sees it.
func InjectInto(s Skill, skillsDir, sessionID string) (string, error) {
	dst := filepath.Join(skillsDir, s.Name)
	if _, err := os.Stat(dst); err == nil {
		if !IsInjected(dst) {
			return "", nil
		}
	} else {
		if err := copyDir(s.Dir, dst); err != nil {
			_ = os.RemoveAll(dst)
			return "", err
		}
	}
	if err := os.WriteFile(filepath.Join(dst, ".gitignore"), []byte(copyIgnore), 0o644); err != nil {
		return "", err
	}
	ids := readMarker(dst)
	if !slices.Contains(ids, sessionID) {
		ids = append(ids, sessionID)
	}
	return dst, writeMarker(dst, ids)
}

// Release removes a session from an injected copy, deleting the copy once no
// session uses it. Folders without the marker are never touched.
func Release(dir, sessionID string) error {
	if !IsInjected(dir) {
		return nil
	}
	var keep []string
	for _, id := range readMarker(dir) {
		if id != sessionID {
			keep = append(keep, id)
		}
	}
	if len(keep) > 0 {
		return writeMarker(dir, keep)
	}
	if err := os.RemoveAll(dir); err != nil {
		return err
	}
	// Remove the repo's skills folder (and .claude or .agents) if gavrio
	// left it empty.
	pruneEmpty(filepath.Dir(dir))
	return nil
}

func readMarker(dir string) []string {
	f, err := os.Open(filepath.Join(dir, InjectedMarker))
	if err != nil {
		return nil
	}
	defer f.Close()
	var ids []string
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		if l := strings.TrimSpace(sc.Text()); l != "" {
			ids = append(ids, l)
		}
	}
	return ids
}

func writeMarker(dir string, ids []string) error {
	return os.WriteFile(filepath.Join(dir, InjectedMarker), []byte(strings.Join(ids, "\n")+"\n"), 0o644)
}

// ---- file helpers ----

func moveDir(src, dst string) error {
	if err := os.Rename(src, dst); err == nil {
		return nil
	}
	// Cross-device, symlinked or locked: copy then delete.
	real := src
	if r, err := filepath.EvalSymlinks(src); err == nil {
		real = r
	}
	if err := copyDir(real, dst); err != nil {
		_ = os.RemoveAll(dst)
		return err
	}
	return os.RemoveAll(src)
}

// isLink reports whether p is itself a symlink or Windows junction.
func isLink(p string) bool {
	fi, err := os.Lstat(p)
	return err == nil && fi.Mode()&(fs.ModeSymlink|fs.ModeIrregular) != 0
}

// linkTarget returns the absolute folder p points to, or "" if p is not a link.
func linkTarget(p string) string {
	if !isLink(p) {
		return ""
	}
	t, err := os.Readlink(p)
	if err != nil {
		return ""
	}
	if !filepath.IsAbs(t) {
		t = filepath.Join(filepath.Dir(p), t)
	}
	return filepath.Clean(t)
}

// copyDir copies a folder, following symlinks and Windows junctions (Go's
// WalkDir and EvalSymlinks treat a junction as a plain file).
func copyDir(src, dst string) error {
	if err := os.MkdirAll(dst, 0o755); err != nil {
		return err
	}
	ents, err := os.ReadDir(src)
	if err != nil {
		return err
	}
	for _, e := range ents {
		if e.Name() == InjectedMarker {
			continue
		}
		from, to := filepath.Join(src, e.Name()), filepath.Join(dst, e.Name())
		isDir := e.IsDir()
		if e.Type()&(fs.ModeSymlink|fs.ModeIrregular) != 0 {
			info, err := os.Stat(from)
			if err != nil {
				return err
			}
			isDir = info.IsDir()
		}
		if isDir {
			err = copyDir(from, to)
		} else {
			err = CopyFile(from, to)
		}
		if err != nil {
			return err
		}
	}
	return nil
}

// CopyFile copies one file, creating parent folders.
func CopyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	info, err := in.Stat()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, info.Mode().Perm())
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}

// ReplaceExecutable copies the program at src to dst, replacing any old
// copy. Windows can't overwrite a running .exe but can rename it aside, so a
// copy in use moves to dst+".old" first.
func ReplaceExecutable(src, dst string) error {
	if r, err := filepath.EvalSymlinks(src); err == nil {
		src = r
	}
	if samePath(src, dst) {
		return nil
	}
	tmp := dst + ".new"
	if err := CopyFile(src, tmp); err != nil {
		return err
	}
	if err := os.Chmod(tmp, 0o755); err != nil {
		return err
	}
	if err := os.Rename(tmp, dst); err != nil {
		old := dst + ".old"
		_ = os.Remove(old)
		if rerr := os.Rename(dst, old); rerr != nil {
			_ = os.Remove(tmp)
			return err
		}
		if err := os.Rename(tmp, dst); err != nil {
			return err
		}
	}
	return nil
}

// WriteFileAtomic writes via a temp file and rename.
func WriteFileAtomic(path string, b []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func samePath(a, b string) bool {
	return strings.EqualFold(filepath.Clean(a), filepath.Clean(b))
}

func shortHash(s string) string {
	h := sha256.Sum256([]byte(strings.ToLower(filepath.Clean(s))))
	return hex.EncodeToString(h[:])[:6]
}
