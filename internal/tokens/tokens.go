// Package tokens estimates how much context skill metadata takes up.
//
// Claude's tokenizer is not public, so counts use OpenAI's o200k_base BPE
// (embedded, works offline) as a proxy. Claude typically produces somewhat
// more tokens for the same text, so these estimates lean conservative.
package tokens

import (
	"fmt"
	"strings"
	"sync"

	"github.com/pkoukk/tiktoken-go"
	tiktoken_loader "github.com/pkoukk/tiktoken-go-loader"
)

// Encoding names the BPE used for estimates.
const Encoding = "o200k_base"

var (
	once sync.Once
	enc  *tiktoken.Tiktoken
	err  error
)

func encoder() (*tiktoken.Tiktoken, error) {
	once.Do(func() {
		tiktoken.SetBpeLoader(tiktoken_loader.NewOfflineLoader())
		enc, err = tiktoken.GetEncoding(Encoding)
	})
	return enc, err
}

// Count returns the estimated token count of text. If the tokenizer cannot
// load it falls back to ~4 characters per token.
func Count(text string) int {
	e, err := encoder()
	if err != nil {
		return (len(text) + 3) / 4
	}
	return len(e.Encode(text, nil, nil))
}

// ListingLine is how one skill appears in an agent's skill listing: the
// metadata an agent keeps in context every turn so it can pick skills itself.
func ListingLine(name, description string) string {
	return fmt.Sprintf("- %s: %s\n", name, strings.Join(strings.Fields(description), " "))
}
