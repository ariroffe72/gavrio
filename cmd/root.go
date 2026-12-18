package cmd

import (
	"os"
	"runtime/debug"

	"github.com/spf13/cobra"
)

// version is set at release time with -ldflags "-X .../cmd.version=v1.2.3".
var version = ""

// Version reports the release version, the module version for
// `go install ...@vX`, or "dev" for a local build.
func Version() string {
	if version != "" {
		return version
	}
	if info, ok := debug.ReadBuildInfo(); ok && info.Main.Version != "" && info.Main.Version != "(devel)" {
		return info.Main.Version
	}
	return "dev"
}

var rootCmd = &cobra.Command{
	Use:   "gavrio",
	Short: "Load the right skills into your coding agent, per prompt",
	Long: `gavrio keeps all your agent skills in one place (~/.gavrio/skills) and,
on every prompt, picks the few that fit and puts them in front of your agent.

Run 'gavrio init' to set it up, 'gavrio save' to see what it saves,
'gavrio upgrade' to update it, and 'gavrio uninstall' to put everything back.

Environment:

- GAVRIO_HOME: where gavrio keeps its files (default ~/.gavrio)
- GAVRIO_API_KEY: decision-model API key; overrides the one in config.json
- GAVRIO_NO_STATS: set to any value to run the hooks without recording stats`,
	Example: `  # Set up gavrio, then restart your coding agent
  gavrio init

  # See how much context it saves, and what it costs
  gavrio save

  # Undo everything
  gavrio uninstall`,
	SilenceUsage: true,
}

// Root returns the root command, for tools such as the docs generator.
func Root() *cobra.Command { return rootCmd }

// Execute runs the root command.
func Execute() {
	rootCmd.Version = Version()
	if err := rootCmd.Execute(); err != nil {
		os.Exit(1)
	}
}
