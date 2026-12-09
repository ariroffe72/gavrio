package cmd

import (
	"context"
	"os"

	"github.com/spf13/cobra"

	"github.com/ariroffe72/gavrio/internal/hookrun"
)

// runCmd is what the installed hooks execute. It reads the hook payload on
// stdin and always exits 0 so a gavrio failure never blocks the agent.
var runCmd = &cobra.Command{
	Use:       "run <agent> <session-start|prompt-submit|session-end>",
	Short:     "Hook entry point (called by the agent, not by you)",
	Hidden:    true,
	Args:      cobra.ExactArgs(2),
	ValidArgs: []string{"claude"},
	Run: func(cmd *cobra.Command, args []string) {
		lg, closeLog := hookrun.Logger()
		defer closeLog()
		defer func() {
			if r := recover(); r != nil {
				lg.Printf("%s: panic: %v", args[1], r)
			}
		}()
		if args[0] != "claude" {
			lg.Printf("run: unsupported agent %q", args[0])
			return
		}
		in, err := hookrun.ReadInput(os.Stdin)
		if err != nil {
			lg.Printf("%s: bad hook input: %v", args[1], err)
			return
		}
		ctx := context.Background()
		switch args[1] {
		case "session-start":
			hookrun.SessionStart(ctx, in, lg)
		case "prompt-submit":
			hookrun.PromptSubmit(ctx, in, os.Stdout, lg)
		case "session-end":
			hookrun.SessionEnd(in, lg)
		default:
			lg.Printf("run: unknown event %q", args[1])
		}
	},
}

func init() {
	rootCmd.AddCommand(runCmd)
}
