// Package embed embeds skill descriptions with a model2vec static embedding
// model and keeps them in a gob-encoded .idx file for dot-product search.
//
// A static model is a table with one vector per vocabulary piece: a text's
// embedding is the mean of its pieces' rows. gavrio reads only the rows a
// text uses straight from model.safetensors, so embedding a prompt needs a
// few MB of memory and no ML runtime.
package embed

import (
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/gob"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/ariroffe72/gavrio/internal/paths"
	"github.com/ariroffe72/gavrio/internal/plugins"
	"github.com/ariroffe72/gavrio/internal/skills"
)

// indexVersion 3: entries carry Plugin (2: model2vec vectors; 1: MiniLM ONNX).
const indexVersion = 3

// maxTokens caps the pieces embedded per text, as model2vec does.
const maxTokens = 512

// modelFiles are what a model2vec repo needs locally.
var modelFiles = []string{"vocab.txt", "model.safetensors", "config.json"}

// LegacyModel is the ONNX model older gavrio versions downloaded.
const LegacyModel = "KnightsAnalytics/all-MiniLM-L6-v2"

// ModelDir is where a Hugging Face model repo is stored locally.
func ModelDir(model string) string {
	return filepath.Join(paths.Models(), strings.ReplaceAll(model, "/", "_"))
}

func modelPresent(dir string) bool {
	for _, f := range modelFiles {
		if _, err := os.Stat(filepath.Join(dir, f)); err != nil {
			return false
		}
	}
	return true
}

// RemoveLegacy deletes the ONNX model older gavrio versions downloaded, and
// reports whether there was one.
func RemoveLegacy() (bool, error) {
	dir := ModelDir(LegacyModel)
	if _, err := os.Stat(dir); err != nil {
		return false, nil
	}
	return true, os.RemoveAll(dir)
}

// EnsureModel downloads the model2vec model if it is not already local.
func EnsureModel(ctx context.Context, model string) (string, error) {
	dir := ModelDir(model)
	if modelPresent(dir) {
		return dir, nil
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	base := strings.TrimRight(os.Getenv("HF_ENDPOINT"), "/")
	if base == "" {
		base = "https://huggingface.co"
	}
	for _, f := range modelFiles {
		dst := filepath.Join(dir, f)
		if _, err := os.Stat(dst); err == nil {
			continue
		}
		url := fmt.Sprintf("%s/%s/resolve/main/%s", base, model, f)
		if err := download(ctx, url, dst); err != nil {
			return "", fmt.Errorf("download %s: %w", model, err)
		}
	}
	return dir, nil
}

func download(ctx context.Context, url, dst string) error {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Minute)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "gavrio")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("%s: %s", url, resp.Status)
	}
	tmp := dst + ".part"
	f, err := os.Create(tmp)
	if err != nil {
		return err
	}
	if _, err := io.Copy(f, resp.Body); err != nil {
		f.Close()
		os.Remove(tmp)
		return err
	}
	if err := f.Close(); err != nil {
		os.Remove(tmp)
		return err
	}
	return os.Rename(tmp, dst)
}

// Embedder embeds text with a local model2vec model.
type Embedder struct {
	tok    *wordPiece
	f      *os.File
	offset int64 // file offset of the embedding table
	rows   int
	dim    int
}

// NewEmbedder opens a local model. It reads the vocabulary and the
// safetensors header, not the embedding table.
func NewEmbedder(_ context.Context, model string) (*Embedder, error) {
	dir := ModelDir(model)
	if !modelPresent(dir) {
		return nil, fmt.Errorf("embedding model %s not found in %s (run `gavrio init`)", model, dir)
	}
	tok, err := loadWordPiece(filepath.Join(dir, "vocab.txt"))
	if err != nil {
		return nil, err
	}
	f, err := os.Open(filepath.Join(dir, "model.safetensors"))
	if err != nil {
		return nil, err
	}
	e := &Embedder{tok: tok, f: f}
	if err := e.readHeader(); err != nil {
		f.Close()
		return nil, fmt.Errorf("%s: %w", model, err)
	}
	return e, nil
}

// readHeader finds the float32 "embeddings" tensor in the safetensors file.
func (e *Embedder) readHeader() error {
	var n uint64
	if err := binary.Read(e.f, binary.LittleEndian, &n); err != nil {
		return err
	}
	if n > 100<<20 {
		return errors.New("safetensors header too large")
	}
	hdr := make([]byte, n)
	if _, err := io.ReadFull(e.f, hdr); err != nil {
		return err
	}
	var tensors map[string]json.RawMessage
	if err := json.Unmarshal(hdr, &tensors); err != nil {
		return err
	}
	raw, ok := tensors["embeddings"]
	if !ok {
		return errors.New("no embeddings tensor (not a model2vec model?)")
	}
	var t struct {
		Dtype   string  `json:"dtype"`
		Shape   []int   `json:"shape"`
		Offsets []int64 `json:"data_offsets"`
	}
	if err := json.Unmarshal(raw, &t); err != nil {
		return err
	}
	if t.Dtype != "F32" || len(t.Shape) != 2 || len(t.Offsets) != 2 {
		return fmt.Errorf("unsupported embeddings tensor %s %v", t.Dtype, t.Shape)
	}
	e.rows, e.dim = t.Shape[0], t.Shape[1]
	e.offset = 8 + int64(n) + t.Offsets[0]
	return nil
}

// Close releases the model file.
func (e *Embedder) Close() { _ = e.f.Close() }

// Embed returns one L2-normalised vector per text.
func (e *Embedder) Embed(_ context.Context, texts []string) ([][]float32, error) {
	out := make([][]float32, len(texts))
	buf := make([]byte, 4*e.dim)
	for i, text := range texts {
		sum := make([]float32, e.dim)
		for _, id := range e.tok.ids(text, maxTokens) {
			if int(id) >= e.rows {
				continue
			}
			if _, err := e.f.ReadAt(buf, e.offset+int64(id)*int64(len(buf))); err != nil {
				return nil, err
			}
			for j := range sum {
				sum[j] += math.Float32frombits(binary.LittleEndian.Uint32(buf[4*j:]))
			}
		}
		// The mean and the sum point the same way, so normalising the sum
		// gives the model2vec (normalised mean) vector.
		out[i] = Normalize(sum)
	}
	return out, nil
}

// Normalize returns v scaled to unit L2 length.
func Normalize(v []float32) []float32 {
	var sum float64
	for _, x := range v {
		sum += float64(x) * float64(x)
	}
	out := make([]float32, len(v))
	if sum == 0 {
		return out
	}
	inv := float32(1 / math.Sqrt(sum))
	for i, x := range v {
		out[i] = x * inv
	}
	return out
}

// ---- index ----

// Entry is one indexed skill.
type Entry struct {
	Name        string
	Title       string
	Description string
	Plugin      string // plugin ID for plugin skills, "" for store skills
	Repo        string // repo skill folder for kept (git-tracked) skills
	Vector      []float32
}

// Index is the gob-serialised search index.
type Index struct {
	Version     int
	Model       string
	ContentHash string
	Dim         int
	Entries     []Entry
}

// ContentHash fingerprints the skill set and model so unchanged skills are
// never re-embedded.
func ContentHash(model string, ss []skills.Skill) string {
	h := sha256.New()
	fmt.Fprintf(h, "v%d\x00%s\n", indexVersion, model)
	for _, s := range ss {
		fmt.Fprintf(h, "%s\x00%s\x00%s\x00%s\x00%s\n", s.Name, s.Title, s.Description, s.Plugin, s.Repo)
	}
	return hex.EncodeToString(h.Sum(nil))
}

// Load reads the index from disk. An index from an older format is an
// error; the next Rebuild replaces it.
func Load() (*Index, error) {
	f, err := os.Open(paths.Index())
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var idx Index
	if err := gob.NewDecoder(f).Decode(&idx); err != nil {
		return nil, err
	}
	if idx.Version != indexVersion {
		return nil, fmt.Errorf("index format %d is out of date (rebuilt at the next session start)", idx.Version)
	}
	return &idx, nil
}

func save(idx *Index) error {
	if err := os.MkdirAll(filepath.Dir(paths.Index()), 0o755); err != nil {
		return err
	}
	tmp := paths.Index() + ".tmp"
	f, err := os.Create(tmp)
	if err != nil {
		return err
	}
	if err := gob.NewEncoder(f).Encode(idx); err != nil {
		f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	return os.Rename(tmp, paths.Index())
}

// Rebuild re-embeds the store's skills, every installed plugin's skills and
// the kept skills of recorded repos if their content hash changed, downloading the model first if needed. It
// reports whether the index was rewritten and how many skills it holds.
func Rebuild(ctx context.Context, model string) (bool, int, error) {
	ss, err := skills.List()
	if err != nil {
		return false, 0, err
	}
	ps, err := plugins.AllSkills()
	if err != nil {
		return false, 0, fmt.Errorf("plugins: %w", err)
	}
	ss = append(ss, ps...)
	ss = append(ss, skills.KeptSkills()...)
	hash := ContentHash(model, ss)
	if old, err := Load(); err == nil && old.ContentHash == hash {
		return false, len(old.Entries), nil
	}
	idx := &Index{Version: indexVersion, Model: model, ContentHash: hash}
	if len(ss) > 0 {
		if _, err := EnsureModel(ctx, model); err != nil {
			return false, 0, err
		}
		emb, err := NewEmbedder(ctx, model)
		if err != nil {
			return false, 0, err
		}
		defer emb.Close()
		texts := make([]string, len(ss))
		for i, s := range ss {
			texts[i] = s.EmbedText()
		}
		vecs, err := emb.Embed(ctx, texts)
		if err != nil {
			return false, 0, err
		}
		for i, s := range ss {
			idx.Entries = append(idx.Entries, Entry{Name: s.Name, Title: s.Title, Description: s.Description, Plugin: s.Plugin, Repo: s.Repo, Vector: vecs[i]})
		}
		idx.Dim = len(vecs[0])
	}
	return true, len(idx.Entries), save(idx)
}

// Hit is a search result.
type Hit struct {
	Entry
	Score float32
	// Scored is false for hits returned without a search (Score unset).
	Scored bool
}

// Search returns the k entries with the highest dot product against q
// (cosine similarity, since every vector is unit length).
func (idx *Index) Search(q []float32, k int) ([]Hit, error) {
	if len(idx.Entries) == 0 {
		return nil, nil
	}
	if len(q) != idx.Dim {
		return nil, errors.New("query dimension does not match index; rebuild it")
	}
	hits := make([]Hit, len(idx.Entries))
	for i, e := range idx.Entries {
		var dot float32
		for j, x := range e.Vector {
			dot += x * q[j]
		}
		hits[i] = Hit{Entry: e, Score: dot, Scored: true}
	}
	sort.Slice(hits, func(i, j int) bool { return hits[i].Score > hits[j].Score })
	if k < len(hits) {
		hits = hits[:k]
	}
	return hits, nil
}

// Filter returns a copy of the index holding only the entries keep accepts.
// Vectors are shared, not copied.
func (idx *Index) Filter(keep func(Entry) bool) *Index {
	out := *idx
	out.Entries = nil
	for _, e := range idx.Entries {
		if keep(e) {
			out.Entries = append(out.Entries, e)
		}
	}
	return &out
}
