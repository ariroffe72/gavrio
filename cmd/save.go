package cmd

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"strconv"
	"strings"
	"text/tabwriter"

	"github.com/spf13/cobra"

	"github.com/ariroffe72/gavrio/internal/config"
	"github.com/ariroffe72/gavrio/internal/savings"
	"github.com/ariroffe72/gavrio/internal/stats"
	"github.com/ariroffe72/gavrio/internal/tokens"
)

var (
	saveJSON    bool
	saveTop     int
	saveContext int
)

// smallStore is the skill count below which the per-skill list is hidden
// unless --top is given: with few skills it says nothing useful.
const smallStore = 20

var saveCmd = &cobra.Command{
	Use:   "save",
	Short: "Show how much context gavrio saves your agent, and what it costs",
	Long: `Show how much context gavrio saves your agent, and what it costs.

Without gavrio, a coding agent loads the name and description of every
installed skill at the start of each session so it can pick skills itself.
gavrio keeps those skills in ~/.gavrio/skills instead, asks a decision model
which ones each prompt needs, and adds back only those. This reports:

- Per session start: the skill list the agent no longer loads.
- Since install: sessions and prompts checked, how often skills were added,
  context saved (not loaded minus added back), the tokens spent on the
  decision model, and how often the agent compacted, with an estimate of
  how many fewer compactions gavrio causes.

Context figures use the o200k_base tokenizer; Claude's usually counts somewhat
more. Decision-model figures are estimated from request and response size.
The compaction estimate is the context freed per session start as a share of
the context window; set yours with --context.`,
	Example: `  # Show the report
  gavrio save

  # Machine-readable report
  gavrio save --json

  # Estimate compactions for a 1M-token context window
  gavrio save --context 1000000`,
	Args: cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		inv, err := savings.Compute()
		if err != nil {
			return err
		}
		events, err := stats.Read()
		if err != nil {
			return err
		}
		cfg, _ := config.Load() // only for the decision model's name
		tot := stats.Sum(events)
		if saveJSON {
			return printSaveJSON(inv, tot, cfg)
		}
		showTop := 0
		if cmd.Flags().Changed("top") || inv.Unique() >= smallStore {
			showTop = saveTop
		}
		printSave(inv, tot, cfg, showTop)
		return nil
	},
}

func printSave(inv savings.Inventory, tot stats.Totals, cfg config.Config, top int) {
	if inv.Unique() == 0 {
		fmt.Println("gavrio: no skills in ~/.gavrio/skills yet. Run 'gavrio init', or start an agent session.")
		return
	}
	fmt.Printf("gavrio: %s (%s tokens) no longer loaded at each session start\n",
		plural(inv.Unique(), "skill", "skills"), n(inv.ListingTokens))
	if dup := inv.Folders - inv.Unique(); dup > 0 || inv.Repo > 0 {
		fmt.Printf("  %d global, %d from repos", inv.Global, inv.Repo)
		if dup > 0 {
			fmt.Printf("; %d duplicate copies counted once", dup)
		}
		fmt.Println()
	}
	fmt.Println()

	if tot.Prompts == 0 && tot.Starts == 0 {
		fmt.Println("Nothing recorded yet. Totals appear after your agent's next session.")
	} else {
		fmt.Printf("Since %s\n", tot.Since.Local().Format("Jan 2, 2006"))
		w := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)
		sessions := n(tot.Sessions)
		note := ""
		if tot.Starts > tot.Sessions {
			note = fmt.Sprintf("(%s starts, counting resumes and compactions)", n(tot.Starts))
		}
		fmt.Fprintf(w, "  Sessions\t%s\t%s\n", sessions, note)
		fmt.Fprintf(w, "  Prompts checked\t%s\t\n", n(tot.Prompts))
		if tot.Injections == 0 {
			fmt.Fprintf(w, "  Skills added\tnone\t(on 0 of %s prompts)\n", n(tot.Prompts))
		} else {
			fmt.Fprintf(w, "  Skills added\t%s\t(on %s of %s prompts)\n", n(tot.Injections), n(tot.PromptsAdded), n(tot.Prompts))
		}
		saved := fmt.Sprintf("(%s not loaded, %s added back)", n(tot.ListingTokens), n(tot.InjectedTokens))
		if tot.Net() < 0 {
			saved = "(more added back than not loaded; this grows with the number of skills)"
		}
		fmt.Fprintf(w, "  Context saved\t%s tokens\t%s\n", n(tot.Net()), saved)
		model := cfg.Model
		if model == "" {
			model = "the decision model"
		}
		switch {
		case tot.DecisionPrompts == 0:
			fmt.Fprintf(w, "  Decision model\tnot measured yet\t(recorded from now on)\n")
		case tot.DecisionPrompts < tot.Prompts:
			fmt.Fprintf(w, "  Decision model\t~%s tokens\t(%s, outside your agent; %s of %s prompts measured)\n",
				n(tot.DecisionTokens), model, n(tot.DecisionPrompts), n(tot.Prompts))
		default:
			fmt.Fprintf(w, "  Decision model\t~%s tokens\t(%s, outside your agent)\n", n(tot.DecisionTokens), model)
		}
		if tot.SourcedStarts == 0 {
			fmt.Fprintf(w, "  Compactions\tnot measured yet\t(recorded from now on)\n")
		} else {
			fmt.Fprintf(w, "  Compactions\t%s\t(%s per 1,000 prompts; about %.1f%% fewer than without gavrio)\n",
				n(tot.Compactions), perThousand(tot.Compactions, tot.SourcedPrompts), fewerCompactions(tot, saveContext))
		}
		w.Flush()
	}

	if inv.Unique() < smallStore {
		fmt.Println()
		fmt.Printf("With %s the saving is small: each adds about %s tokens to every session start,\n",
			plural(inv.Unique(), "skill", "skills"), n(inv.ListingTokens/inv.Unique()))
		fmt.Println("so it grows with every skill you add.")
	}

	if top > 0 {
		fmt.Println()
		fmt.Println("Largest skill listings (tokens)")
		w := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)
		for i, it := range inv.Items {
			if i == top {
				fmt.Fprintf(w, "  ... %d more\t\n", len(inv.Items)-top)
				break
			}
			origin := ""
			if it.Origin != "global" {
				origin = it.Origin
			}
			fmt.Fprintf(w, "  %s\t%s\t%s\n", it.Name, n(it.Tokens), origin)
		}
		w.Flush()
	}
	fmt.Println()
	fmt.Printf("Context uses the %s tokenizer (Claude's counts somewhat more); decision-model\n", tokens.Encoding)
	fmt.Println("tokens are estimated from request size.")
}

func printSaveJSON(inv savings.Inventory, tot stats.Totals, cfg config.Config) error {
	type item struct {
		Name   string `json:"name"`
		Store  string `json:"store"`
		Origin string `json:"origin"`
		Tokens int    `json:"tokens"`
		Copies int    `json:"copies"`
	}
	items := make([]item, len(inv.Items))
	for i, it := range inv.Items {
		items[i] = item{it.Name, it.Store, it.Origin, it.Tokens, it.Copies}
	}
	out := map[string]any{
		"tokenizer": tokens.Encoding,
		"skills": map[string]any{
			"unique":                     inv.Unique(),
			"folders":                    inv.Folders,
			"global":                     inv.Global,
			"repo":                       inv.Repo,
			"listing_tokens_per_session": inv.ListingTokens,
			"items":                      items,
		},
		"totals": map[string]any{
			"since":                     tot.Since,
			"sessions":                  tot.Sessions,
			"session_starts":            tot.Starts,
			"prompts":                   tot.Prompts,
			"prompts_with_skills_added": tot.PromptsAdded,
			"skills_added":              tot.Injections,
			"not_loaded_tokens":         tot.ListingTokens,
			"added_back_tokens":         tot.InjectedTokens,
			"net_tokens":                tot.Net(),
			"decision_model":            cfg.Model,
			"decision_tokens_estimate":  tot.DecisionTokens,
			"decision_prompts_measured": tot.DecisionPrompts,
			"compactions":               tot.Compactions,
			"starts_with_source":        tot.SourcedStarts,
			"prompts_with_source":       tot.SourcedPrompts,
			"context_window":            saveContext,
			"fewer_compactions_pct":     fewerCompactions(tot, saveContext),
		},
	}
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	return enc.Encode(out)
}

func n(v int) string {
	s := strconv.Itoa(v)
	neg := strings.HasPrefix(s, "-")
	s = strings.TrimPrefix(s, "-")
	var b strings.Builder
	for i, c := range s {
		if i > 0 && (len(s)-i)%3 == 0 {
			b.WriteByte(',')
		}
		b.WriteRune(c)
	}
	if neg {
		return "-" + b.String()
	}
	return b.String()
}

func plural(v int, one, many string) string {
	if v == 1 {
		return "1 " + one
	}
	return n(v) + " " + many
}

// fewerCompactions estimates how many fewer compactions the agent needs.
// The agent compacts when work fills the room its fixed context leaves in the
// window; gavrio frees the listing (net of what it adds back) on every start,
// so the same work fits in about that share fewer compactions.
func fewerCompactions(tot stats.Totals, window int) float64 {
	if tot.Starts == 0 || window <= 0 || tot.Net() <= 0 {
		return 0
	}
	freed := float64(tot.Net()) / float64(tot.Starts)
	return math.Round(1000*freed/float64(window)) / 10 // percent, one decimal
}

func perThousand(count, prompts int) string {
	if prompts == 0 {
		return "0"
	}
	return strconv.FormatFloat(1000*float64(count)/float64(prompts), 'f', 1, 64)
}

func init() {
	saveCmd.Flags().IntVar(&saveContext, "context", 200000, "your agent's context window in tokens, for the compaction estimate")
	saveCmd.Flags().BoolVar(&saveJSON, "json", false, "print the report as JSON")
	saveCmd.Flags().IntVar(&saveTop, "top", 5, "list the N skills with the largest listings (shown by default from 20 skills; 0 hides it)")
	rootCmd.AddCommand(saveCmd)
}
