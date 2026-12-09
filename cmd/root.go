package cmd

import (
	"os"

	"github.com/spf13/cobra"
)

var rootCmd = &cobra.Command{
	Use:   "gavrio",
	Short: "Load the right skills into your coding agent, per prompt",
	Long: `gavrio keeps all your agent skills in one place (~/.gavrio/skills) and,
on every prompt, picks the few that fit and puts them in front of your agent.

Run 'gavrio init' to set it up.`,
	SilenceUsage: true,
}

// Execute runs the root command.
func Execute() {
	if err := rootCmd.Execute(); err != nil {
		os.Exit(1)
	}
}
