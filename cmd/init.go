package cmd

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"

	"github.com/spf13/cobra"

	"github.com/ariroffe72/gavrio/internal/antigravity"
	"github.com/ariroffe72/gavrio/internal/claude"
	"github.com/ariroffe72/gavrio/internal/codex"
	"github.com/ariroffe72/gavrio/internal/config"
	"github.com/ariroffe72/gavrio/internal/embed"
	"github.com/ariroffe72/gavrio/internal/hookrun"
	"github.com/ariroffe72/gavrio/internal/paths"
)

var (
	initProvider string
	initModel    string
	initAPIKey   string
	initBaseURL  string
	initYes      bool
)

// agentDetectors reports which coding agents are installed.
var agentDetectors = map[string]func() bool{
	"claude":      claude.Detected,
	"codex":       codex.Detected,
	"antigravity": antigravity.Detected,
}

var initCmd = &cobra.Command{
	Use:   "init",
	Short: "Set up gavrio: decision model, embedding model, agent hooks, skill store",
	Long: `Set up gavrio on this machine:

  1. Choose the decision model provider, model and API key (saved to ~/.gavrio/config.json).
  2. Install the gavrio runtime the hooks call (~/.gavrio/bin).
  3. Download the local embedding model (model2vec static embeddings, ~30 MB).
  4. Detect your coding agents and run 'gavrio hook <agent>' for each.
  5. Move your global skills into ~/.gavrio/skills and build the search index.

Restart your coding agent afterwards. init asks for each choice a flag
doesn't give; with --yes it asks nothing and uses defaults. GAVRIO_API_KEY, if
set, overrides the stored key. Undo it all with 'gavrio uninstall'.`,
	Example: `  # Set up interactively
  gavrio init

  # Set up without questions (for scripts)
  gavrio init --provider openrouter --model jev-latest --api-key "$KEY" --yes

  # Use your own System One endpoint
  gavrio init --provider custom --base-url https://example.com/v1 --api-key "$KEY"`,
	Args: cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		ctx := cmd.Context()
		if ctx == nil {
			ctx = context.Background()
		}

		// 1. Decision model.
		cfg, err := setupProvider(cmd)
		if err != nil {
			return err
		}
		if err := config.Save(cfg); err != nil {
			return err
		}
		fmt.Printf("Saved config to %s\n\n", paths.Config())

		// 2. Runtime.
		bin, err := installRuntime()
		if err != nil {
			return fmt.Errorf("install gavrio runtime: %w", err)
		}
		fmt.Printf("Installed gavrio runtime at %s\n", bin)

		// 3. Embedding model.
		fmt.Printf("Fetching embedding model %s ...\n", cfg.EmbeddingModel)
		dir, err := embed.EnsureModel(ctx, cfg.EmbeddingModel)
		if err != nil {
			return err
		}
		fmt.Printf("Embedding model ready in %s\n", dir)
		if removed, err := embed.RemoveLegacy(); err != nil {
			fmt.Printf("Could not remove the old embedding model: %v\n", err)
		} else if removed {
			fmt.Printf("Removed the old embedding model (%s)\n", embed.LegacyModel)
		}
		fmt.Println()

		// 4. Agents.
		var found []string
		for name, detected := range agentDetectors {
			if detected() {
				found = append(found, name)
			}
		}
		sort.Strings(found)
		if len(found) == 0 {
			fmt.Printf("No supported coding agent found (looked for %s, %s and %s).\n", paths.ClaudeSettings(), paths.CodexHome(), paths.AntigravityCLIDir())
			fmt.Println("Install one, then run 'gavrio hook claude', 'gavrio hook codex' or 'gavrio hook antigravity'.")
			return nil
		}
		fmt.Printf("Found coding agents: %s\n", strings.Join(found, ", "))
		hookYes = initYes
		installed := 0
		for _, agent := range found {
			fmt.Printf("\n> gavrio hook %s\n", agent)
			err := supportedAgents[agent](cmd)
			switch {
			case errors.Is(err, errSkipped):
			case err != nil:
				fmt.Printf("gavrio hook %s failed: %v\n", agent, err)
			default:
				installed++
			}
		}
		if installed == 0 {
			fmt.Println("\nNo hooks installed; your skills were left where they are.")
			return nil
		}

		// 5. Skills.
		fmt.Printf("\nMoving global skills from %s into %s ...\n", strings.Join(hookrun.SkillDirs(""), ", "), paths.Skills())
		res, err := hookrun.Sync(ctx, cfg, "")
		for _, m := range res.Moved {
			fmt.Printf("  moved %s\n", m.From)
		}
		if err != nil {
			return err
		}
		fmt.Printf("Indexed %d skills in %s\n", res.Indexed, paths.Index())
		fmt.Println("\nDone. Repo skills (.claude/skills, .agents/skills) are collected the next time you start a session in that repo.")
		fmt.Println("To undo all of this and put your skills back, run 'gavrio uninstall'.")
		return nil
	},
}

// setupProvider builds the config from flags, the existing config and prompts.
func setupProvider(cmd *cobra.Command) (config.Config, error) {
	cfg, err := config.Load()
	if err != nil {
		return cfg, err
	}
	flagsGiven := cmd.Flags().Changed("provider") || cmd.Flags().Changed("model") ||
		cmd.Flags().Changed("api-key") || cmd.Flags().Changed("base-url")

	if config.Exists() && !flagsGiven && cfg.APIKey != "" {
		fmt.Printf("Decision model: %s via %s\n", cfg.Model, cfg.Provider)
		if initYes || !confirm("Change it?") {
			return cfg, nil
		}
	}
	interactive := !initYes

	if cmd.Flags().Changed("provider") {
		cfg.Provider = initProvider
	} else if interactive {
		cfg.Provider = ask("Decision model provider (openrouter, typesafe, custom)", cfg.Provider)
	}
	cfg.Provider = strings.ToLower(cfg.Provider)

	switch {
	case cmd.Flags().Changed("base-url"):
		cfg.BaseURL = initBaseURL
	case config.Providers[cfg.Provider] != "":
		cfg.BaseURL = config.Providers[cfg.Provider]
	case interactive:
		cfg.BaseURL = ask("System One base URL (gavrio POSTs to <base>/systemone)", cfg.BaseURL)
	}
	if cfg.BaseURL == "" {
		return cfg, fmt.Errorf("unknown provider %q: pass --base-url", cfg.Provider)
	}

	if cmd.Flags().Changed("model") {
		cfg.Model = initModel
	} else if interactive {
		cfg.Model = ask("Decision model", cfg.Model)
	}

	switch {
	case cmd.Flags().Changed("api-key"):
		cfg.APIKey = initAPIKey
	case interactive:
		prompt := "API key"
		if cfg.APIKey != "" {
			prompt += " (Enter keeps the current one)"
		}
		if k := askSecret(prompt); k != "" {
			cfg.APIKey = k
		}
	}
	if cfg.APIKey == "" {
		fmt.Println("Warning: no API key set; skill selection stays off until you add one (or set GAVRIO_API_KEY).")
	}
	return cfg, nil
}

func init() {
	initCmd.Flags().StringVar(&initProvider, "provider", config.DefaultProvider, "decision model provider: openrouter, typesafe or custom")
	initCmd.Flags().StringVar(&initModel, "model", config.DefaultModel, "decision model id")
	initCmd.Flags().StringVar(&initAPIKey, "api-key", "", "decision model API key")
	initCmd.Flags().StringVar(&initBaseURL, "base-url", "", "System One base URL, e.g. https://api.typesafe.ai/v1 (for a custom provider)")
	initCmd.Flags().BoolVarP(&initYes, "yes", "y", false, "accept defaults and edit agent settings without asking")
	rootCmd.AddCommand(initCmd)
}
