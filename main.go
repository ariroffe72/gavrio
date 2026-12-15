/*
Copyright © 2026 NAME HERE <EMAIL ADDRESS>
*/
package main

import "github.com/ariroffe72/gavrio/cmd"

// Regenerate the CLI reference in docs/cli with `go generate ./...`.
//go:generate go run ./internal/tools/docgen -out ./docs/cli -frontmatter

func main() {
	cmd.Execute()
}
