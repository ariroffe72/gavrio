package cmd

import (
	"bytes"
	"context"
	"io"
	"log"
	"os"
	"os/exec"
	"strings"

	"github.com/spf13/cobra"

	"github.com/ariroffe72/gavrio/internal/agents"
	"github.com/ariroffe72/gavrio/internal/hookrun"
)

// childEnv marks the worker process the hook entry point re-executes.
const childEnv = "GAVRIO_HOOK_CHILD"

// runCmd is what the installed hooks execute. It reads the hook payload on
// stdin and always exits 0 so a gavrio failure never blocks the agent.
//
// recover() cannot catch Go runtime fatals such as "out of memory": those
// exit with status 2, which Claude Code reads as "block this prompt". So the
// process the agent starts only supervises: it runs the real work in a child
// copy of itself, forwards the child's output when it succeeds, and logs and
// swallows any crash.
var runCmd = &cobra.Command{
	Use:       "run <agent> <session-start|prompt-submit|session-end|turn-end>",
	Short:     "Hook entry point (called by the agent, not by you)",
	Hidden:    true,
	Args:      cobra.ExactArgs(2),
	ValidArgs: agents.Names(),
	Run: func(cmd *cobra.Command, args []string) {
		lg, closeLog := hookrun.Logger()
		defer closeLog()
		if os.Getenv(childEnv) == "1" {
			runHook(args, lg)
			return
		}
		superviseHook(args, lg)
	},
}

// superviseHook runs the hook in a child process and never fails itself.
func superviseHook(args []string, lg *log.Logger) {
	input, err := io.ReadAll(os.Stdin)
	if err != nil {
		lg.Printf("%s: read hook input: %v", args[1], err)
		return
	}
	exe, err := os.Executable()
	if err != nil {
		lg.Printf("%s: find executable: %v", args[1], err)
		return
	}
	var stdout, stderr bytes.Buffer
	child := exec.Command(exe, "run", args[0], args[1])
	child.Env = append(os.Environ(), childEnv+"=1")
	child.Stdin = bytes.NewReader(input)
	child.Stdout = &stdout
	child.Stderr = &stderr
	if err := child.Run(); err != nil {
		lg.Printf("%s: worker failed (%v), skipped: %s", args[1], err, firstLine(stderr.String()))
		return
	}
	_, _ = os.Stdout.Write(stdout.Bytes())
}

// runHook does the hook's work (in the child process).
func runHook(args []string, lg *log.Logger) {
	defer func() {
		if r := recover(); r != nil {
			lg.Printf("%s: panic: %v", args[1], r)
		}
	}()
	ag, ok := agents.Get(args[0])
	if !ok {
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
		hookrun.SessionStart(ctx, ag, in, lg)
	case "prompt-submit":
		hookrun.PromptSubmit(ctx, ag, in, os.Stdout, lg)
	case "session-end":
		hookrun.SessionEnd(in, lg)
	case "turn-end":
		hookrun.TurnEnd(in, lg)
	default:
		lg.Printf("run: unknown event %q", args[1])
	}
}

// firstLine keeps the log entry short: the reason, not the whole trace.
func firstLine(s string) string {
	s = strings.TrimSpace(s)
	for _, line := range strings.Split(s, "\n") {
		line = strings.TrimSpace(line)
		if line != "" && !strings.HasPrefix(line, "runtime:") {
			return line
		}
	}
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		return s[:i]
	}
	return s
}

func init() {
	rootCmd.AddCommand(runCmd)
}
