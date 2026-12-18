package cmd

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/spf13/cobra"

	"github.com/ariroffe72/gavrio/internal/agents"
	"github.com/ariroffe72/gavrio/internal/antigravity"
	"github.com/ariroffe72/gavrio/internal/claude"
	"github.com/ariroffe72/gavrio/internal/codex"
	"github.com/ariroffe72/gavrio/internal/hookrun"
	"github.com/ariroffe72/gavrio/internal/paths"
	"github.com/ariroffe72/gavrio/internal/skills"
)

var (
	uninstallYes    bool
	uninstallDryRun bool
	uninstallPurge  bool
)

var uninstallCmd = &cobra.Command{
	Use:   "uninstall",
	Short: "Remove gavrio's hooks and move every skill back where it came from",
	Long: `Undo gavrio. In order:

  1. remove gavrio's hooks from ~/.claude/settings.json, and the name-only
     skill listing (skillListingMaxDescChars) if gavrio added it, from
     ~/.codex/hooks.json, and gavrio's Antigravity plugin
     (~/.gemini/config/plugins/gavrio)
  2. delete the skill copies gavrio put in repos (only folders it marked)
  3. move each skill in ~/.gavrio/skills back to the folder it came from;
     skills gavrio has no record of go to ~/.claude/skills

A skill is never put back over something already at its old path, or into a
repo that no longer exists: it stays in ~/.gavrio/skills and is listed.
Running uninstall again picks up where a stopped run left off.

~/.gavrio is kept (config, stats, logs) unless you pass --purge, which deletes
it once every skill is back. Restart open Claude Code sessions afterwards:
they keep the hooks they started with.`,
	Example: `  # See what would happen, without changing anything
  gavrio uninstall --dry-run

  # Put everything back, asking first
  gavrio uninstall

  # Put everything back and delete ~/.gavrio, without asking
  gavrio uninstall --yes --purge`,
	Args: cobra.NoArgs,
	RunE: runUninstall,
}

func runUninstall(cmd *cobra.Command, args []string) error {
	items, err := skills.PlanRestore()
	if err != nil {
		return err
	}
	settings := paths.ClaudeSettings()
	_, statErr := os.Stat(settings)
	hasSettings := statErr == nil

	printPlan(items, hasSettings, settings)
	if uninstallDryRun {
		fmt.Println("\nDry run: nothing changed.")
		return nil
	}
	if !uninstallYes && !confirm("Continue?") {
		fmt.Println("Nothing changed.")
		return nil
	}
	fmt.Println()

	// Hooks first: a session starting during the restore would otherwise
	// move skills straight back into the store.
	if hasSettings {
		if err := claude.Uninstall(); err != nil {
			return fmt.Errorf("remove hooks from %s: %w (nothing else changed)", settings, err)
		}
		fmt.Printf("Removed gavrio's hooks from %s\n", settings)
	}
	codexHooked := codex.Installed()
	if codexHooked {
		if err := codex.Uninstall(); err != nil {
			return fmt.Errorf("remove hooks from %s: %w", paths.CodexHooks(), err)
		}
		fmt.Printf("Removed gavrio's hooks from %s\n", paths.CodexHooks())
	}
	agyHooked := antigravity.Installed()
	if agyHooked {
		if err := antigravity.Uninstall(); err != nil {
			return fmt.Errorf("remove plugin %s: %w", paths.AntigravityPlugin(), err)
		}
		fmt.Printf("Removed gavrio's Antigravity plugin (%s)\n", paths.AntigravityPlugin())
	}

	removed, injErr := hookrun.RemoveAllInjected()
	if removed > 0 {
		fmt.Printf("Removed %s gavrio added to repos\n", plural(removed, "skill copy", "skill copies"))
	}
	if injErr != nil {
		fmt.Printf("Could not remove some copies: %v\n", injErr)
	}

	results := skills.Restore(items)
	restored := 0
	var left, failed []skills.RestoreItem
	for _, it := range results {
		switch {
		case it.Done():
			restored++
		case it.Err != nil:
			failed = append(failed, it)
		default:
			left = append(left, it)
		}
	}
	if restored > 0 {
		fmt.Printf("Restored %s\n", plural(restored, "skill", "skills"))
	}
	for _, it := range failed {
		fmt.Printf("Could not restore %s to %s: %v\n", it.Name, it.Origin, it.Err)
	}
	if len(left) > 0 {
		fmt.Printf("Left %d in %s:\n", len(left), paths.Skills())
		for _, it := range left {
			fmt.Printf("  %s -> %s (%s)\n", it.Name, it.Origin, reason(it))
		}
	}
	if old := uncheckedRestored(results); old > 0 {
		fmt.Printf("Note: %s came back as plain folders. gavrio didn't record links when it\n", plural(old, "skill", "skills"))
		fmt.Println("moved them; if any used to be a symlink or junction, its target still has the original.")
	}

	if uninstallPurge {
		switch {
		case len(left) > 0 || len(failed) > 0 || injErr != nil:
			fmt.Printf("\nKept %s: some skills or copies are still there (see above).\n", paths.Root())
		case runningFromRoot():
			fmt.Printf("\nKept %s: this gavrio runs from inside it. Run 'gavrio uninstall --purge' from\n", paths.Root())
			fmt.Println("the gavrio on your PATH, or delete the folder yourself.")
		default:
			if err := os.RemoveAll(paths.Root()); err != nil {
				fmt.Printf("\nCould not delete %s: %v\n", paths.Root(), err)
			} else {
				fmt.Printf("\nDeleted %s\n", paths.Root())
			}
		}
	}
	if hasSettings {
		fmt.Println("\nRestart open Claude Code sessions; they keep gavrio's hooks until then.")
	}
	if codexHooked {
		fmt.Println("Restart open Codex sessions too.")
	}
	if agyHooked {
		fmt.Println("Restart open Antigravity CLI sessions too.")
	}
	if len(failed) > 0 || injErr != nil {
		return errors.New("uninstall finished with errors; run it again after fixing them")
	}
	return nil
}

func printPlan(items []skills.RestoreItem, hasSettings bool, settings string) {
	global, repos := 0, map[string]int{}
	globalDirs := map[string]int{}
	var globalOrder []string
	for _, a := range agents.All() {
		for _, d := range a.GlobalSkills() {
			if _, ok := globalDirs[d]; !ok {
				globalDirs[d] = 0
				globalOrder = append(globalOrder, d)
			}
		}
	}
	waiting := 0
	for _, it := range items {
		switch it.Action {
		case skills.RestoreMove, skills.RestoreRelink:
			dir := ""
			for _, d := range globalOrder {
				if samePath(filepath.Dir(it.Origin), d) {
					dir = d
				}
			}
			if dir != "" {
				global++
				globalDirs[dir]++
			} else {
				repos[filepath.Base(filepath.Dir(filepath.Dir(filepath.Dir(it.Origin))))]++
			}
		default:
			waiting++
		}
	}
	if hasSettings {
		fmt.Printf("gavrio will remove its Claude Code hooks from %s", settings)
	} else {
		fmt.Print("gavrio will")
	}
	moving := global
	for _, c := range repos {
		moving += c
	}
	if moving == 0 && waiting == 0 {
		fmt.Println(", and has no skills to move back.")
		return
	}
	if hasSettings {
		fmt.Print(" and")
	}
	fmt.Printf(" move %s back:\n", plural(moving, "skill", "skills"))
	for _, d := range globalOrder {
		if c := globalDirs[d]; c > 0 {
			fmt.Printf("  %d to %s\n", c, d)
		}
	}
	if len(repos) > 0 {
		names := make([]string, 0, len(repos))
		count := 0
		for name, c := range repos {
			names = append(names, name)
			count += c
		}
		sort.Strings(names)
		fmt.Printf("  %d to their repos (%s)\n", count, strings.Join(names, ", "))
	}
	if waiting > 0 {
		fmt.Printf("  %d stay in %s:\n", waiting, paths.Skills())
		for _, it := range items {
			if it.Action != skills.RestoreMove && it.Action != skills.RestoreRelink {
				fmt.Printf("    %s -> %s (%s)\n", it.Name, it.Origin, reason(it))
			}
		}
	}
}

func reason(it skills.RestoreItem) string {
	switch it.Action {
	case skills.RestoreConflict:
		return "something already exists there"
	case skills.RestoreMissing:
		return "that repo no longer exists"
	case skills.RestoreChanged:
		return "it was a link and its stored copy has changed; the link target is untouched"
	}
	return it.Action
}

// uncheckedRestored counts restored skills that were moved before gavrio
// recorded links, and were not themselves links in the store.
func uncheckedRestored(items []skills.RestoreItem) int {
	n := 0
	for _, it := range items {
		if it.Done() && it.Unchecked {
			n++
		}
	}
	return n
}

func runningFromRoot() bool {
	exe, err := os.Executable()
	if err != nil {
		return false
	}
	rel, err := filepath.Rel(paths.Root(), exe)
	return err == nil && !strings.HasPrefix(rel, "..")
}

func samePath(a, b string) bool {
	return strings.EqualFold(filepath.Clean(a), filepath.Clean(b))
}

func init() {
	uninstallCmd.Flags().BoolVarP(&uninstallYes, "yes", "y", false, "don't ask before changing anything")
	uninstallCmd.Flags().BoolVar(&uninstallDryRun, "dry-run", false, "show what would happen and change nothing")
	uninstallCmd.Flags().BoolVar(&uninstallPurge, "purge", false, "also delete ~/.gavrio once every skill is back")
	rootCmd.AddCommand(uninstallCmd)
}
