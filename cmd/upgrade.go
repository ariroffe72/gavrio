package cmd

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"

	"github.com/ariroffe72/gavrio/internal/agents"
	"github.com/ariroffe72/gavrio/internal/antigravity"
	"github.com/ariroffe72/gavrio/internal/paths"
	"github.com/ariroffe72/gavrio/internal/skills"
	"github.com/ariroffe72/gavrio/internal/upgrade"
)

var (
	upgradeCheck   bool
	upgradeVersion string
	upgradeFinish  bool
)

var upgradeCmd = &cobra.Command{
	Use:   "upgrade",
	Short: "Update gavrio and the copies your agents' hooks run",
	Long: `upgrade downloads the latest gavrio release for this machine, checks it
against the release's checksums.txt, and replaces this gavrio binary.

The hooks don't run that binary: they run their own copy in ~/.gavrio/bin,
and Antigravity's plugin has another. upgrade updates those too, so every
agent runs the new version from its next session. Your settings, hooks
and skills are left as they are.`,
	Example: `  # Update to the latest release
  gavrio upgrade

  # See whether there is one, without installing it
  gavrio upgrade --check

  # Install a specific release
  gavrio upgrade --version v0.4.1`,
	Args: cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		if upgradeFinish {
			return finishUpgrade(Version())
		}
		return runUpgrade(cmd.Context())
	},
}

func runUpgrade(ctx context.Context) error {
	if ctx == nil {
		ctx = context.Background()
	}
	current := Version()
	runtimeV, hasRuntime := runtimeVersion()

	target := upgradeVersion
	if target == "" {
		latest, err := upgrade.Latest(ctx)
		if err != nil {
			return fmt.Errorf("find the latest release: %w", err)
		}
		target = latest
	} else if !strings.HasPrefix(target, "v") {
		target = "v" + target
	}

	selfNeeds := upgradeVersion != "" && target != current || upgrade.Newer(target, current)
	runtimeNeeds := hasRuntime && runtimeV != target && (upgradeVersion != "" || upgrade.Newer(target, runtimeV))

	if upgradeCheck {
		fmt.Printf("gavrio %s installed, latest release %s\n", current, target)
		if hasRuntime && runtimeV != current {
			fmt.Printf("The hooks run %s.\n", runtimeV)
		}
		if selfNeeds || runtimeNeeds {
			fmt.Println("Run 'gavrio upgrade' to update.")
		} else {
			fmt.Println("Up to date.")
		}
		return nil
	}
	if !selfNeeds && !runtimeNeeds {
		fmt.Printf("gavrio %s is up to date.\n", current)
		return nil
	}

	self, err := os.Executable()
	if err != nil {
		return err
	}
	if r, err := filepath.EvalSymlinks(self); err == nil {
		self = r
	}
	// Windows can't delete a running binary, so the last upgrade left it
	// renamed; it isn't running any more.
	_ = os.Remove(self + ".old")
	if !selfNeeds {
		// This binary is already the target; only the hooks' copies lag.
		return finishUpgrade(Version())
	}

	fmt.Printf("Downloading gavrio %s ...\n", target)
	tmp, err := os.MkdirTemp("", "gavrio-upgrade-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	bin, err := upgrade.Fetch(ctx, target, tmp)
	if err != nil {
		return err
	}
	fmt.Println("Checksum verified.")
	if err := skills.ReplaceExecutable(bin, self); err != nil {
		if errors.Is(err, os.ErrPermission) {
			return fmt.Errorf("can't replace %s (%w); re-run the install script, or run this with permission to write there", self, err)
		}
		return fmt.Errorf("replace %s: %w", self, err)
	}
	fmt.Printf("Updated %s: %s -> %s\n", self, current, target)

	// The new binary finishes, so its own idea of the runtime and plugin
	// layout applies.
	fin := exec.Command(self, "upgrade", "--finish")
	var errOut strings.Builder
	fin.Stdout, fin.Stderr = os.Stdout, &errOut
	if err := fin.Run(); err != nil {
		// Releases before v0.4.2 have no 'upgrade --finish'. The file at
		// self is the new binary either way, so copy it from here.
		if err := finishUpgrade(target); err != nil {
			return fmt.Errorf("update the hooks' copy of gavrio: %w\n%s", err, errOut.String())
		}
	}
	return nil
}

// finishUpgrade copies this binary, which is gavrio version, to where the
// hooks run it if gavrio was set up, and refreshes the Antigravity plugin.
func finishUpgrade(version string) error {
	if _, err := os.Stat(paths.RuntimeBinary()); err != nil {
		fmt.Println("No hooks installed yet; run 'gavrio init' to set gavrio up.")
		return nil
	}
	dst, err := installRuntime()
	if err != nil {
		return err
	}
	if antigravity.Installed() {
		if err := antigravity.Install(dst, pluginVersionOf(version)); err != nil {
			return fmt.Errorf("update the Antigravity plugin: %w", err)
		}
	}
	var hooked []string
	for _, ag := range agents.All() {
		if ag.Hooked() {
			hooked = append(hooked, ag.Title)
		}
	}
	fmt.Printf("Updated the copy of gavrio the hooks run (%s)", dst)
	if len(hooked) > 0 {
		fmt.Printf(", used by %s", strings.Join(hooked, ", "))
	}
	fmt.Println(".")
	fmt.Println("New agent sessions use it; sessions already open keep the old one until restarted.")
	return nil
}

// runtimeVersion asks the hooks' copy of gavrio for its version.
func runtimeVersion() (string, bool) {
	bin := paths.RuntimeBinary()
	if _, err := os.Stat(bin); err != nil {
		return "", false
	}
	out, err := exec.Command(bin, "--version").Output()
	if err != nil {
		return "", true
	}
	f := strings.Fields(string(out))
	if len(f) == 0 {
		return "", true
	}
	return f[len(f)-1], true
}

func init() {
	upgradeCmd.Flags().BoolVar(&upgradeCheck, "check", false, "only report whether a newer release exists")
	upgradeCmd.Flags().StringVar(&upgradeVersion, "version", "", "install this release (e.g. v0.4.1) instead of the latest")
	upgradeCmd.Flags().BoolVar(&upgradeFinish, "finish", false, "")
	_ = upgradeCmd.Flags().MarkHidden("finish")
	rootCmd.AddCommand(upgradeCmd)
}
