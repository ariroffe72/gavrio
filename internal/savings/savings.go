// Package savings works out how much skill metadata gavrio keeps out of an
// agent's context.
//
// Without gavrio, an agent loads every installed skill's name and description
// into each session so it can choose skills itself. With gavrio those skills
// live in ~/.gavrio/skills, outside the agent's view, and only the few picked
// for a prompt are put back.
package savings

import (
	"path/filepath"
	"slices"
	"sort"
	"strings"

	"github.com/ariroffe72/gavrio/internal/agents"
	"github.com/ariroffe72/gavrio/internal/skills"
	"github.com/ariroffe72/gavrio/internal/tokens"
)

// Item is one unique skill and the listing tokens it would cost.
type Item struct {
	Name   string // name the agent would list (frontmatter name, else folder)
	Store  string // folder in ~/.gavrio/skills
	Origin string // "global", "repo" or "unknown"
	Tokens int
	Copies int // store folders holding this same skill
}

// Inventory is the store, de-duplicated.
type Inventory struct {
	Items         []Item
	Folders       int // skill folders in the store
	ListingTokens int // tokens of the unique skills' listing lines
	Global, Repo  int // unique skills by origin
}

// Compute reads the store. The same skill moved in from several repos (same
// name and description) is counted once, since an agent would list it once.
func Compute() (Inventory, error) {
	ss, err := skills.List()
	if err != nil {
		return Inventory{}, err
	}
	manifest := skills.Manifest()
	var globalRoots []string
	for _, ag := range agents.All() {
		for _, d := range ag.GlobalSkills() {
			globalRoots = append(globalRoots, strings.ToLower(filepath.Clean(d))+string(filepath.Separator))
		}
	}

	inv := Inventory{Folders: len(ss)}
	byKey := map[string]int{}
	for _, s := range ss {
		name := s.Title
		if name == "" {
			name = s.Name
		}
		// Identical copies gavrio stored once still count as folders.
		extra := len(manifest[s.Name].Copies)
		inv.Folders += extra
		key := strings.ToLower(name) + "\x00" + strings.Join(strings.Fields(s.Description), " ")
		if i, ok := byKey[key]; ok {
			inv.Items[i].Copies += 1 + extra
			continue
		}
		origin := "unknown"
		if m, ok := manifest[s.Name]; ok {
			o := strings.ToLower(filepath.Clean(m.Origin))
			if slices.ContainsFunc(globalRoots, func(r string) bool { return strings.HasPrefix(o, r) }) {
				origin = "global"
			} else {
				origin = "repo"
			}
		}
		n := tokens.Count(tokens.ListingLine(name, s.Description))
		byKey[key] = len(inv.Items)
		inv.Items = append(inv.Items, Item{Name: name, Store: s.Name, Origin: origin, Tokens: n, Copies: 1 + extra})
		inv.ListingTokens += n
		switch origin {
		case "global":
			inv.Global++
		case "repo":
			inv.Repo++
		}
	}
	sort.SliceStable(inv.Items, func(i, j int) bool { return inv.Items[i].Tokens > inv.Items[j].Tokens })
	return inv, nil
}

// Unique is the number of distinct skills.
func (inv Inventory) Unique() int { return len(inv.Items) }
