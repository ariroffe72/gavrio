package cmd

import (
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"github.com/ariroffe72/gavrio/internal/agents"
	"github.com/ariroffe72/gavrio/internal/antigravity"
	"github.com/ariroffe72/gavrio/internal/claude"
	"github.com/ariroffe72/gavrio/internal/codex"
	"github.com/ariroffe72/gavrio/internal/paths"
)

var (
	hookYes       bool
	hookUninstall bool
)

// supportedAgents maps an agent name to its installer.
var supportedAgents = map[string]func(cmd *cobra.Command) error{
	"claude":      hookClaude,
	"codex":       hookCodex,
	"antigravity": hookAntigravity,
}

var hookCmd = &cobra.Command{
	Use:   "hook <agent>",
	Short: "Install gavrio's hooks into a coding agent (supported: claude, codex, antigravity)",
	Long: `Install gavrio's hooks into a coding agent's user-level settings so they
apply to every project on this machine.

For Claude Code this edits ~/.claude/settings.json (after asking, and after
saving a backup next to it) and adds:

- SessionStart: move global and repo skills into ~/.gavrio/skills and re-index
  them, along with the skills of installed plugins. Skills git tracks stay in
  the repo and are indexed in place
- UserPromptSubmit: pick the best skills for the prompt, copy store skills into
  the repo (each copy ignored by git) and name plugin and repo skills for the
  agent to load
- SessionEnd: remove the skills gavrio copied into the repo

It also sets skillListingMaxDescChars to 1, so Claude Code lists skills by
name only, unless you have already set it. Hooks run gavrio directly, with no
shell, so they work whether Claude Code uses Git Bash or PowerShell.

For Codex this edits ~/.codex/hooks.json ($CODEX_HOME/hooks.json) and adds
the same three hooks. Sessions then move skills from ~/.agents/skills,
~/.codex/skills and each repo's .agents/skills into the store, and picked
skills are copied into the repo's .agents/skills. Codex runs new or changed
hooks only after you trust them in /hooks. Codex plugin skills aren't picked
yet; Codex still lists them itself.

For Antigravity CLI this installs a plugin, ~/.gemini/config/plugins/gavrio,
because UserPromptSubmit exists only for Antigravity plugins. The plugin
carries its own copy of gavrio (plugin hooks run only programs inside the
plugin), which every 'gavrio hook' updates. Its hooks are SessionStart,
UserPromptSubmit and Stop: Antigravity has no session-end event, so picked
skills are removed at the end of each turn and copied back if a later prompt
picks them again. Sessions move skills from ~/.agents/skills,
~/.gemini/config/skills, ~/.gemini/antigravity-cli/skills, ~/.gemini/skills
and each repo's .agents/skills into the store. Antigravity plugin skills
aren't picked yet.

All agents share one store, so a skill installed for one agent can be picked
for the other. A skill linked from ~/.claude/skills into ~/.agents/skills is
stored once, and 'gavrio uninstall' puts back both the folder and the link.

Running it again replaces gavrio's hooks instead of adding them twice, and
updates the copy of gavrio the hooks run (~/.gavrio/bin). --uninstall removes
only the hooks and leaves your skills in ~/.gavrio/skills; to put the skills
back too, use 'gavrio uninstall'.`,
	Example: `  # Install or update the Claude Code hooks, asking first
  gavrio hook claude

  # Same, without the question (for scripts)
  gavrio hook claude --yes

  # Install the Codex hooks, then trust them in Codex with /hooks
  gavrio hook codex

  # Install the Antigravity CLI plugin
  gavrio hook antigravity

  # Remove only the hooks
  gavrio hook claude --uninstall`,
	Args:      cobra.ExactArgs(1),
	ValidArgs: agents.Names(),
	RunE: func(cmd *cobra.Command, args []string) error {
		agent := strings.ToLower(args[0])
		install, ok := supportedAgents[agent]
		if !ok {
			return fmt.Errorf("unsupported agent %q (supported: %s)", args[0], strings.Join(agents.Names(), ", "))
		}
		return install(cmd)
	},
}

func hookClaude(cmd *cobra.Command) error {
	settings := paths.ClaudeSettings()
	if hookUninstall {
		if err := claude.Uninstall(); err != nil {
			return err
		}
		fmt.Printf("Removed gavrio's hooks (and its name-only skill listing) from %s\n", settings)
		return nil
	}

	fmt.Printf("gavrio will add SessionStart, UserPromptSubmit and SessionEnd hooks to %s,\n", settings)
	fmt.Println("and list skills by name only there (skillListingMaxDescChars), unless you set it already.")
	fmt.Println("Other settings and hooks are kept, and a backup is saved next to the file.")
	if !hookYes && !confirm("Edit "+settings+"?") {
		fmt.Println("Skipped: Claude Code hooks not installed.")
		return errSkipped
	}

	bin, err := installRuntime()
	if err != nil {
		return fmt.Errorf("install gavrio runtime: %w", err)
	}
	backup, err := claude.Install(bin)
	if err != nil {
		return err
	}
	if backup != "" {
		fmt.Printf("Backed up settings to %s\n", backup)
	}
	fmt.Printf("Installed Claude Code hooks (they run %s)\n", bin)
	return nil
}

func hookCodex(cmd *cobra.Command) error {
	file := paths.CodexHooks()
	if hookUninstall {
		if err := codex.Uninstall(); err != nil {
			return err
		}
		fmt.Printf("Removed gavrio's hooks from %s\n", file)
		return nil
	}

	fmt.Printf("gavrio will add SessionStart, UserPromptSubmit and SessionEnd hooks to %s.\n", file)
	fmt.Printf("From then on, sessions move skills from %s, %s and each repo's .agents/skills\n", paths.AgentsGlobalSkills(), paths.CodexLegacySkills())
	fmt.Println("into the store. Other hooks are kept, and a backup is saved next to the file.")
	if !hookYes && !confirm("Edit "+file+"?") {
		fmt.Println("Skipped: Codex hooks not installed.")
		return errSkipped
	}

	bin, err := installRuntime()
	if err != nil {
		return fmt.Errorf("install gavrio runtime: %w", err)
	}
	backup, err := codex.Install(bin)
	if err != nil {
		return err
	}
	if backup != "" {
		fmt.Printf("Backed up hooks to %s\n", backup)
	}
	fmt.Printf("Installed Codex hooks (they run %s)\n", bin)
	fmt.Println("Codex runs new hooks only once you trust them: open Codex, run /hooks and")
	fmt.Println("trust gavrio's three hooks. Until then Codex skips them and nothing changes.")
	return nil
}

func hookAntigravity(cmd *cobra.Command) error {
	dir := paths.AntigravityPlugin()
	if hookUninstall {
		if err := antigravity.Uninstall(); err != nil {
			return err
		}
		fmt.Printf("Removed gavrio's Antigravity plugin (%s)\n", dir)
		return nil
	}

	fmt.Printf("gavrio will install an Antigravity plugin in %s\n", dir)
	fmt.Println("with SessionStart, UserPromptSubmit and Stop hooks. From then on, sessions move skills")
	fmt.Printf("from %s, %s\n", paths.AgentsGlobalSkills(), strings.Join(paths.AntigravityGlobalSkills(), ", "))
	fmt.Println("and each repo's .agents/skills into the store.")
	if !hookYes && !confirm("Install the plugin?") {
		fmt.Println("Skipped: Antigravity plugin not installed.")
		return errSkipped
	}

	bin, err := installRuntime()
	if err != nil {
		return fmt.Errorf("install gavrio runtime: %w", err)
	}
	if err := antigravity.Install(bin, pluginVersion()); err != nil {
		return err
	}
	fmt.Printf("Installed the Antigravity plugin (it runs %s)\n", antigravity.Binary())
	fmt.Println("Start a new Antigravity CLI session to load it; 'agy plugin list' should show gavrio.")
	return nil
}

// pluginVersion is gavrio's version without the leading v, as plugin
// manifests expect.
func pluginVersion() string { return pluginVersionOf(Version()) }

// pluginVersionOf is pluginVersion for a given gavrio version.
func pluginVersionOf(version string) string {
	v := strings.TrimPrefix(version, "v")
	if v == "" || v == "dev" || v == "(devel)" {
		return "0.0.0"
	}
	return v
}

// errSkipped means the user declined; callers treat it as a non-error.
var errSkipped = fmt.Errorf("skipped")

func init() {
	hookCmd.Flags().BoolVarP(&hookYes, "yes", "y", false, "edit the agent's settings without asking")
	hookCmd.Flags().BoolVar(&hookUninstall, "uninstall", false, "remove gavrio's hooks instead")
	rootCmd.AddCommand(hookCmd)
}
