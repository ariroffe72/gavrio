// Command docgen writes gavrio's CLI reference, one Markdown file per command,
// for people and for LLMs. Regenerate with `go generate ./...` from the repo
// root, which runs:
//
//	go run ./internal/tools/docgen -out ./docs/cli -frontmatter
package main

import (
	"flag"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"
	"github.com/spf13/cobra/doc"

	"github.com/ariroffe72/gavrio/cmd"
)

func main() {
	out := flag.String("out", "./docs/cli", "output directory")
	format := flag.String("format", "markdown", "markdown|man|rest")
	front := flag.Bool("frontmatter", false, "prepend YAML front matter (title, slug, description) to markdown")
	flag.Parse()

	root := cmd.Root()
	root.DisableAutoGenTag = true // stable, reproducible files (no timestamp footer)

	// Start from an empty folder so docs for removed commands don't linger.
	if err := os.RemoveAll(*out); err != nil {
		log.Fatal(err)
	}
	if err := os.MkdirAll(*out, 0o755); err != nil {
		log.Fatal(err)
	}

	switch *format {
	case "markdown":
		if !*front {
			if err := doc.GenMarkdownTree(root, *out); err != nil {
				log.Fatal(err)
			}
			break
		}
		shorts := map[string]string{} // file name (no extension) -> Short
		order := map[string]int{}     // file name -> place in the site's sidebar (index.md is 1)
		walk(root, func(c *cobra.Command) {
			name := strings.ReplaceAll(c.CommandPath(), " ", "_")
			shorts[name] = c.Short
			order[name] = len(order) + 2
		})
		prep := func(filename string) string {
			name := strings.TrimSuffix(filepath.Base(filename), filepath.Ext(filename))
			title := strings.ReplaceAll(name, "_", " ")
			desc := shorts[name]
			if desc == "" {
				desc = "CLI reference for " + title
			}
			return fmt.Sprintf("---\ntitle: %q\nslug: %q\ndescription: %q\nnav_order: %d\n---\n\n", title, name, desc, order[name])
		}
		link := func(name string) string { return strings.ToLower(name) }
		if err := doc.GenMarkdownTreeCustom(root, *out, prep, link); err != nil {
			log.Fatal(err)
		}
		if err := writeIndex(root, *out); err != nil {
			log.Fatal(err)
		}
	case "man":
		hdr := &doc.GenManHeader{Title: strings.ToUpper(root.Name()), Section: "1"}
		if err := doc.GenManTree(root, hdr, *out); err != nil {
			log.Fatal(err)
		}
	case "rest":
		if err := doc.GenReSTTree(root, *out); err != nil {
			log.Fatal(err)
		}
	default:
		log.Fatalf("unknown format: %s", *format)
	}
}

// writeIndex writes index.md, the landing page GitHub Pages serves for the
// folder: what gavrio is, and a table linking every command's page. Jekyll
// renders the .md links as links to the generated .html pages.
func writeIndex(root *cobra.Command, out string) error {
	var b strings.Builder
	fmt.Fprintf(&b, "---\ntitle: %q\ndescription: %q\nnav_order: 1\n---\n\n", root.Name()+" CLI reference", root.Short)
	fmt.Fprintf(&b, "# %s CLI reference\n\n%s.\n\n", root.Name(), root.Short)
	if root.Long != "" {
		b.WriteString(strings.TrimSpace(root.Long) + "\n\n")
	}
	b.WriteString("## Commands\n\n| Command | What it does |\n| --- | --- |\n")
	walk(root, func(c *cobra.Command) {
		name := strings.ReplaceAll(c.CommandPath(), " ", "_")
		fmt.Fprintf(&b, "| [`%s`](%s.md) | %s |\n", c.CommandPath(), strings.ToLower(name), c.Short)
	})
	return os.WriteFile(filepath.Join(out, "index.md"), []byte(b.String()), 0o644)
}

// walk visits c and every command under it that gets a docs page.
func walk(c *cobra.Command, fn func(*cobra.Command)) {
	fn(c)
	for _, sub := range c.Commands() {
		if sub.IsAvailableCommand() && !sub.IsAdditionalHelpTopicCommand() {
			walk(sub, fn)
		}
	}
}
