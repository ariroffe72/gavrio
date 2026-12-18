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
		order := map[string]int{}     // file name -> place in the site's sidebar
		walk(root, func(c *cobra.Command) {
			name := strings.ReplaceAll(c.CommandPath(), " ", "_")
			shorts[name] = c.Short
			order[name] = len(order) + 1
		})
		prep := func(filename string) string {
			name := strings.TrimSuffix(filepath.Base(filename), filepath.Ext(filename))
			title := strings.ReplaceAll(name, "_", " ")
			desc := shorts[name]
			if desc == "" {
				desc = "CLI reference for " + title
			}
			extra := ""
			if name == root.Name() {
				// This page is published as index.md; keep its old address working.
				extra = fmt.Sprintf("redirect_from: \"/cli/%s.html\"\n", name)
			}
			return fmt.Sprintf("---\ntitle: %q\nslug: %q\ndescription: %q\nnav_order: %d\n%s---\n\n", title, name, desc, order[name], extra)
		}
		// The root command's page is the folder's index.md, the landing page
		// GitHub Pages serves for docs/cli; Jekyll turns the .md links into
		// links to the generated .html pages.
		rootFile := root.Name() + ".md"
		link := func(name string) string {
			if name == rootFile {
				return "index.md"
			}
			return strings.ToLower(name)
		}
		if err := doc.GenMarkdownTreeCustom(root, *out, prep, link); err != nil {
			log.Fatal(err)
		}
		if err := os.Rename(filepath.Join(*out, rootFile), filepath.Join(*out, "index.md")); err != nil {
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

// walk visits c and every command under it that gets a docs page.
func walk(c *cobra.Command, fn func(*cobra.Command)) {
	fn(c)
	for _, sub := range c.Commands() {
		if sub.IsAvailableCommand() && !sub.IsAdditionalHelpTopicCommand() {
			walk(sub, fn)
		}
	}
}
