// Package embed embeds skill descriptions locally with Hugot's pure Go
// backend and keeps them in a gob-encoded .idx file for dot-product search.
package embed

import (
	"context"
	"crypto/sha256"
	"encoding/gob"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/knights-analytics/hugot"
	"github.com/knights-analytics/hugot/pipelines"

	"github.com/ariroffe72/gavrio/internal/paths"
	"github.com/ariroffe72/gavrio/internal/skills"
)

const indexVersion = 1

// ModelDir is where a Hugging Face model repo is stored locally.
func ModelDir(model string) string {
	return filepath.Join(paths.Models(), strings.ReplaceAll(model, "/", "_"))
}

func modelPresent(dir string) bool {
	if _, err := os.Stat(filepath.Join(dir, "tokenizer.json")); err != nil {
		return false
	}
	_, err := os.Stat(filepath.Join(dir, "model.onnx"))
	return err == nil
}

// EnsureModel downloads the ONNX embedding model if it is not already local.
func EnsureModel(ctx context.Context, model string) (string, error) {
	dir := ModelDir(model)
	if modelPresent(dir) {
		return dir, nil
	}
	if err := os.MkdirAll(paths.Models(), 0o755); err != nil {
		return "", err
	}
	opts := hugot.NewDownloadOptions()
	opts.OnnxFilePath = "model.onnx"
	// Download through a scratch cache we delete afterwards, instead of
	// leaving a second copy of the model in ~/.cache/huggingface.
	cache, err := os.MkdirTemp(paths.Models(), ".download-")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(cache)
	opts.CacheDir = cache
	// The downloader logs harmless lock-file warnings on Windows; hide them.
	log.SetOutput(io.Discard)
	defer log.SetOutput(os.Stderr)
	got, err := hugot.DownloadModel(ctx, model, paths.Models(), opts)
	if err != nil {
		return "", fmt.Errorf("download %s: %w", model, err)
	}
	return got, nil
}

// Embedder wraps a Hugot feature-extraction pipeline.
type Embedder struct {
	session  *hugot.Session
	pipeline *pipelines.FeatureExtractionPipeline
}

// NewEmbedder loads a local model with the pure Go backend.
func NewEmbedder(ctx context.Context, model string) (*Embedder, error) {
	dir := ModelDir(model)
	if !modelPresent(dir) {
		return nil, fmt.Errorf("embedding model %s not found in %s (run `gavrio init`)", model, dir)
	}
	session, err := hugot.NewGoSession(ctx)
	if err != nil {
		return nil, err
	}
	cfg := hugot.FeatureExtractionConfig{
		ModelPath:    dir,
		Name:         "gavrio-embed",
		OnnxFilename: "model.onnx",
	}
	p, err := hugot.NewPipeline(session, cfg)
	if err != nil {
		_ = session.Destroy()
		return nil, err
	}
	return &Embedder{session: session, pipeline: p}, nil
}

// Close releases the Hugot session.
func (e *Embedder) Close() { _ = e.session.Destroy() }

// Embed batch-embeds texts and returns L2-normalised vectors.
func (e *Embedder) Embed(ctx context.Context, texts []string) ([][]float32, error) {
	const batch = 32
	out := make([][]float32, 0, len(texts))
	for i := 0; i < len(texts); i += batch {
		j := min(i+batch, len(texts))
		res, err := e.pipeline.RunPipeline(ctx, texts[i:j])
		if err != nil {
			return nil, err
		}
		for _, v := range res.Embeddings {
			out = append(out, Normalize(v))
		}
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
		fmt.Fprintf(h, "%s\x00%s\x00%s\n", s.Name, s.Title, s.Description)
	}
	return hex.EncodeToString(h.Sum(nil))
}

// Load reads the index from disk.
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

// Rebuild re-embeds the store if its content hash changed. It reports
// whether the index was rewritten and how many skills it holds.
func Rebuild(ctx context.Context, model string) (bool, int, error) {
	ss, err := skills.List()
	if err != nil {
		return false, 0, err
	}
	hash := ContentHash(model, ss)
	if old, err := Load(); err == nil && old.ContentHash == hash && old.Version == indexVersion {
		return false, len(old.Entries), nil
	}
	idx := &Index{Version: indexVersion, Model: model, ContentHash: hash}
	if len(ss) > 0 {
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
			idx.Entries = append(idx.Entries, Entry{Name: s.Name, Title: s.Title, Description: s.Description, Vector: vecs[i]})
		}
		idx.Dim = len(vecs[0])
	}
	return true, len(idx.Entries), save(idx)
}

// Hit is a search result.
type Hit struct {
	Entry
	Score float32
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
		hits[i] = Hit{Entry: e, Score: dot}
	}
	sort.Slice(hits, func(i, j int) bool { return hits[i].Score > hits[j].Score })
	if k < len(hits) {
		hits = hits[:k]
	}
	return hits, nil
}
