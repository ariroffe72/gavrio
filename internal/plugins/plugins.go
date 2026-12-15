// Package plugins reads the skills that ship with Claude Code plugins.
//
// gavrio cannot move these skills: a plugin also carries commands, agents,
// hooks and MCP servers, and its install folder is replaced on every update.
// Instead gavrio indexes them where they are, Claude Code lists them by name
// only (see claude.ListingLimitKey), and the hook names the ones a prompt
// needs so the agent loads them through its Skill tool.
package plugins

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/ariroffe72/gavrio/internal/paths"
	"github.com/ariroffe72/gavrio/internal/skills"
)

// Plugin is one installed Claude Code plugin.
type Plugin struct {
	ID   string // e.g. "vercel@claude-plugins-official"
	Name string // e.g. "vercel", the prefix of its skills' names
	Root string // install folder
}

// InstalledFile is Claude Code's record of installed plugins.
func InstalledFile() string {
	return filepath.Join(paths.ClaudeDir(), "plugins", "installed_plugins.json")
}

// Installed returns every installed plugin, sorted by ID. A plugin installed
// more than once (user and project scope) is returned once, preferring the
// user-scope install.
func Installed() ([]Plugin, error) {
	b, err := os.ReadFile(InstalledFile())
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var f struct {
		Plugins map[string][]struct {
			Scope       string `json:"scope"`
			InstallPath string `json:"installPath"`
		} `json:"plugins"`
	}
	if err := json.Unmarshal(b, &f); err != nil {
		return nil, err
	}
	var out []Plugin
	for id, installs := range f.Plugins {
		root := ""
		for _, in := range installs {
			if in.InstallPath != "" && (root == "" || in.Scope == "user") {
				root = in.InstallPath
			}
		}
		if root == "" {
			continue
		}
		name, _, _ := strings.Cut(id, "@")
		out = append(out, Plugin{ID: id, Name: name, Root: root})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out, nil
}

// Enabled returns the IDs of plugins enabled for a session started in cwd:
// enabledPlugins from the user settings, then the project's
// .claude/settings.json and .claude/settings.local.json, later files
// overriding earlier ones. A plugin not listed anywhere is off.
func Enabled(cwd string) map[string]bool {
	on := map[string]bool{}
	files := []string{paths.ClaudeSettings()}
	if cwd != "" {
		files = append(files,
			filepath.Join(cwd, ".claude", "settings.json"),
			filepath.Join(cwd, ".claude", "settings.local.json"))
	}
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			continue
		}
		var s struct {
			EnabledPlugins map[string]bool `json:"enabledPlugins"`
		}
		if json.Unmarshal(b, &s) != nil {
			continue
		}
		for id, v := range s.EnabledPlugins {
			on[id] = v
		}
	}
	return on
}

// Skills returns a plugin's skills that the agent can call: those in
// skills/<name>/SKILL.md and in any extra folders named by the manifest's
// "skills" field. Skills marked disable-model-invocation are skipped, since
// Claude Code does not list them to the agent.
func Skills(p Plugin) []skills.Skill {
	dirs := []string{filepath.Join(p.Root, "skills")}
	dirs = append(dirs, manifestSkillDirs(p.Root)...)
	seen := map[string]bool{}
	var out []skills.Skill
	add := func(dir string) {
		fm, err := skills.ParseFrontmatter(filepath.Join(dir, "SKILL.md"))
		if err != nil || fm.NoModel {
			return
		}
		name := p.Name + ":" + filepath.Base(dir)
		if seen[name] {
			return
		}
		seen[name] = true
		out = append(out, skills.Skill{
			Name: name, Title: name, Description: fm.Description, Dir: dir, Plugin: p.ID,
		})
	}
	for _, d := range dirs {
		if isSkill(d) {
			add(d)
			continue
		}
		ents, err := os.ReadDir(d)
		if err != nil {
			continue
		}
		for _, e := range ents {
			if sub := filepath.Join(d, e.Name()); e.IsDir() && isSkill(sub) {
				add(sub)
			}
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

// AllSkills returns the skills of every installed plugin, enabled or not, so
// the index does not change when a plugin is switched on or off. Callers
// filter by Enabled.
func AllSkills() ([]skills.Skill, error) {
	ps, err := Installed()
	if err != nil {
		return nil, err
	}
	var out []skills.Skill
	for _, p := range ps {
		out = append(out, Skills(p)...)
	}
	return out, nil
}

// manifestSkillDirs reads extra skill paths from .claude-plugin/plugin.json,
// where "skills" is a path or a list of paths relative to the plugin root.
func manifestSkillDirs(root string) []string {
	b, err := os.ReadFile(filepath.Join(root, ".claude-plugin", "plugin.json"))
	if err != nil {
		return nil
	}
	var m struct {
		Skills json.RawMessage `json:"skills"`
	}
	if json.Unmarshal(b, &m) != nil || len(m.Skills) == 0 {
		return nil
	}
	var list []string
	var one string
	if json.Unmarshal(m.Skills, &one) == nil {
		list = []string{one}
	} else {
		_ = json.Unmarshal(m.Skills, &list)
	}
	var out []string
	for _, rel := range list {
		if rel == "" || filepath.IsAbs(rel) {
			continue
		}
		p := filepath.Clean(filepath.Join(root, rel))
		// Stay inside the plugin folder.
		if r, err := filepath.Rel(root, p); err != nil || strings.HasPrefix(r, "..") {
			continue
		}
		out = append(out, p)
	}
	return out
}

func isSkill(dir string) bool {
	_, err := os.Stat(filepath.Join(dir, "SKILL.md"))
	return err == nil
}
