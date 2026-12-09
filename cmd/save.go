package cmd

import (
	"encoding/json"
	"fmt"
	"os"
	"strconv"
	"strings"
	"text/tabwriter"

	"github.com/spf13/cobra"

	"github.com/ariroffe72/gavrio/internal/savings"
	"github.com/ariroffe72/gavrio/internal/stats"
	"github.com/ariroffe72/gavrio/internal/tokens"
)

var (
	saveJSON bool
	saveTop  int
)

var saveCmd = &cobra.Command{
	Use:   "save",
	Short: "Show how many tokens gavrio keeps out of your agent's context",
	Long: `Show how many tokens gavrio keeps out of your agent's context.

Without gavrio, a coding agent loads the name and description of every
installed skill into each session so it can pick skills itself. gavrio keeps
those skills in ~/.gavrio/skills instead and only adds back the few chosen for
each prompt. This reports:

  per session  the listing tokens of every unique skill gavrio manages
  so far       sessions and prompts seen by the hooks, tokens kept out, and
               tokens added back by injected skills

Token counts are estimates using the o200k_base tokenizer; Claude's tokenizer
usually produces somewhat more, so real savings tend to be higher.`,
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
		tot := stats.Sum(events)
		resent := resentTokens(events)
		if saveJSON {
			return printSaveJSON(inv, tot, resent)
		}
		printSave(inv, tot, resent)
		return nil
	},
}

// resentTokens: agents send their context again with every prompt, so the
// listing kept out of a session is also left out of each prompt's input.
func resentTokens(events []stats.Event) int {
	listing := map[string]int{}
	total := 0
	for _, e := range events {
		switch e.Kind {
		case stats.KindSession:
			listing[e.Session] = e.ListingTokens
		case stats.KindPrompt:
			total += listing[e.Session]
		}
	}
	return total
}

func printSave(inv savings.Inventory, tot stats.Totals, resent int) {
	fmt.Println("gavrio save: context kept out of your coding agent")
	fmt.Println()
	if inv.Unique() == 0 {
		fmt.Println("No skills in ~/.gavrio/skills yet. Run 'gavrio init', or start an agent session.")
		return
	}

	w := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)
	origin := fmt.Sprintf("%d global, %d from repos", inv.Global, inv.Repo)
	if other := inv.Unique() - inv.Global - inv.Repo; other > 0 {
		origin += fmt.Sprintf(", %d other", other)
	}
	if dup := inv.Folders - inv.Unique(); dup > 0 {
		origin += fmt.Sprintf("; %d duplicate copies counted once", dup)
	}
	fmt.Fprintf(w, "Skills managed\t%s\t(%s)\n", n(inv.Unique()), origin)
	fmt.Fprintf(w, "Kept out per session\t%s tokens\t(names + descriptions the agent no longer loads)\n", n(inv.ListingTokens))
	w.Flush()
	fmt.Println()

	if tot.Sessions == 0 {
		fmt.Println("No sessions recorded yet. Totals appear after your agent's next session.")
	} else {
		fmt.Printf("Since %s\n", tot.Since.Local().Format("Jan 2, 2006"))
		w = tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)
		fmt.Fprintf(w, "  Sessions\t%s\n", n(tot.Sessions))
		fmt.Fprintf(w, "  Prompts routed\t%s\n", n(tot.Prompts))
		fmt.Fprintf(w, "  Kept out of sessions\t%s tokens\n", n(tot.ListingTokens))
		fmt.Fprintf(w, "  Added back by gavrio\t%s tokens\t(%s)\n", n(tot.InjectedTokens), plural(tot.Injections, "skill added", "skills added"))
		fmt.Fprintf(w, "  Net context saved\t%s tokens\t%s\n", n(tot.Net()), pct(tot.Net(), tot.ListingTokens))
		if resent > 0 {
			fmt.Fprintf(w, "  Input not resent\t%s tokens\t(listing x prompts; before prompt caching)\n", n(resent))
		}
		w.Flush()
	}

	if saveTop > 0 {
		fmt.Println()
		fmt.Println("Largest skill listings")
		w = tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)
		for i, it := range inv.Items {
			if i == saveTop {
				fmt.Fprintf(w, "  ... %d more\t\n", len(inv.Items)-saveTop)
				break
			}
			fmt.Fprintf(w, "  %s\t%s\t%s\n", it.Name, n(it.Tokens), it.Origin)
		}
		w.Flush()
	}
	fmt.Println()
	fmt.Printf("Estimates use the %s tokenizer; Claude's usually counts somewhat more.\n", tokens.Encoding)
}

func printSaveJSON(inv savings.Inventory, tot stats.Totals, resent int) error {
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
			"since":                   tot.Since,
			"sessions":                tot.Sessions,
			"prompts":                 tot.Prompts,
			"injections":              tot.Injections,
			"kept_out_tokens":         tot.ListingTokens,
			"added_back_tokens":       tot.InjectedTokens,
			"net_tokens":              tot.Net(),
			"input_not_resent_tokens": resent,
		},
	}
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	return enc.Encode(out)
}

// n formats an integer with thousands separators.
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

func pct(part, whole int) string {
	if whole <= 0 {
		return ""
	}
	if part < 0 {
		// Small stores: injected skills can cost more than the listing saved.
		return "(more added back than kept out; savings grow with the number of skills)"
	}
	return fmt.Sprintf("(%.0f%% of what would have loaded)", 100*float64(part)/float64(whole))
}

func init() {
	saveCmd.Flags().BoolVar(&saveJSON, "json", false, "print the report as JSON")
	saveCmd.Flags().IntVar(&saveTop, "top", 5, "list the N skills with the largest listings (0 to hide)")
	rootCmd.AddCommand(saveCmd)
}
