// Package config stores the decision-model provider settings in ~/.gavrio/config.json.
package config

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"

	"github.com/ariroffe72/gavrio/internal/paths"
)

// Known System One providers and their base URLs. gavrio POSTs to
// <base_url>/systemone, so a custom provider needs the same API.
var Providers = map[string]string{
	"openrouter": "https://openrouter.ai/api/v1",
	"typesafe":   "https://api.typesafe.ai/v1",
}

const (
	DefaultProvider       = "openrouter"
	DefaultModel          = "jev-latest"
	DefaultEmbeddingModel = "minishlab/potion-base-8M"

	// legacyEmbeddingModel is the ONNX model older versions used; the pure Go
	// embedder cannot run it, so configs naming it move to the default.
	legacyEmbeddingModel = "KnightsAnalytics/all-MiniLM-L6-v2"
)

type Config struct {
	Provider       string  `json:"provider"`
	BaseURL        string  `json:"base_url"`
	Model          string  `json:"model"`
	APIKey         string  `json:"api_key,omitempty"`
	Threshold      float64 `json:"threshold"`       // minimum decision-model confidence (0-1)
	Candidates     int     `json:"candidates"`      // nearest neighbours sent to the decision model
	MaxSkills      int     `json:"max_skills"`      // skills copied into the repo per prompt
	MinScore       float64 `json:"min_score"`       // embedding similarity a candidate needs (0-1); -1 sends all
	EmbeddingModel string  `json:"embedding_model"` // Hugging Face repo of the model2vec embedding model
}

func Default() Config {
	return Config{
		Provider:       DefaultProvider,
		BaseURL:        Providers[DefaultProvider],
		Model:          DefaultModel,
		Threshold:      0.5,
		Candidates:     10,
		MaxSkills:      3,
		MinScore:       0.25,
		EmbeddingModel: DefaultEmbeddingModel,
	}
}

// Load reads the config, filling unset fields with defaults.
// GAVRIO_API_KEY overrides the stored key.
func Load() (Config, error) {
	c := Default()
	b, err := os.ReadFile(paths.Config())
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return c, err
	}
	if err == nil {
		if err := json.Unmarshal(b, &c); err != nil {
			return c, err
		}
	}
	d := Default()
	if c.BaseURL == "" {
		c.BaseURL = Providers[c.Provider]
	}
	if c.Threshold <= 0 {
		c.Threshold = d.Threshold
	}
	if c.Candidates <= 0 {
		c.Candidates = d.Candidates
	}
	if c.MinScore == 0 {
		c.MinScore = d.MinScore
	}
	if c.MaxSkills <= 0 {
		c.MaxSkills = d.MaxSkills
	}
	if c.EmbeddingModel == "" || c.EmbeddingModel == legacyEmbeddingModel {
		c.EmbeddingModel = d.EmbeddingModel
	}
	if k := os.Getenv("GAVRIO_API_KEY"); k != "" {
		c.APIKey = k
	}
	return c, nil
}

// Exists reports whether a config file has been written.
func Exists() bool {
	_, err := os.Stat(paths.Config())
	return err == nil
}

// Save writes the config with owner-only permissions (it holds the API key).
func Save(c Config) error {
	if err := os.MkdirAll(filepath.Dir(paths.Config()), 0o700); err != nil {
		return err
	}
	b, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(paths.Config(), append(b, '\n'), 0o600)
}
