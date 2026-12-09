package embed

import (
	"bufio"
	"os"
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"
)

// wordPiece is a BERT uncased WordPiece tokenizer (the BertNormalizer,
// BertPreTokenizer and WordPiece model of a Hugging Face tokenizer.json),
// enough for model2vec models built on BERT-style vocabularies.
type wordPiece struct {
	vocab map[string]int32
	unk   int32
}

const maxWordChars = 100

func loadWordPiece(path string) (*wordPiece, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	wp := &wordPiece{vocab: make(map[string]int32, 32768), unk: -1}
	sc := bufio.NewScanner(f)
	var id int32
	for sc.Scan() {
		tok := strings.TrimRight(sc.Text(), "\r")
		if _, dup := wp.vocab[tok]; !dup {
			wp.vocab[tok] = id
		}
		id++
	}
	if err := sc.Err(); err != nil {
		return nil, err
	}
	if u, ok := wp.vocab["[UNK]"]; ok {
		wp.unk = u
	}
	return wp, nil
}

// ids tokenizes text without special tokens and drops unknown pieces, as
// model2vec does, keeping at most max ids.
func (wp *wordPiece) ids(text string, max int) []int32 {
	var out []int32
	for _, word := range preTokenize(normalize(text)) {
		for _, id := range wp.word(word) {
			if id == wp.unk {
				continue
			}
			out = append(out, id)
			if len(out) == max {
				return out
			}
		}
	}
	return out
}

// word splits one pre-token greedily into the longest vocabulary pieces.
func (wp *wordPiece) word(w string) []int32 {
	r := []rune(w)
	if len(r) > maxWordChars {
		return []int32{wp.unk}
	}
	var ids []int32
	for start := 0; start < len(r); {
		end := len(r)
		found := int32(-1)
		for ; end > start; end-- {
			piece := string(r[start:end])
			if start > 0 {
				piece = "##" + piece
			}
			if id, ok := wp.vocab[piece]; ok {
				found = id
				break
			}
		}
		if found < 0 {
			return []int32{wp.unk}
		}
		ids = append(ids, found)
		start = end
	}
	return ids
}

// normalize applies BertNormalizer: clean control characters, space out CJK
// characters, lowercase and strip accents.
func normalize(s string) string {
	var b strings.Builder
	for _, r := range s {
		switch {
		case r == 0 || r == unicode.ReplacementChar:
		case r == '\t' || r == '\n' || r == '\r' || unicode.Is(unicode.Zs, r):
			b.WriteByte(' ')
		case unicode.IsControl(r) || unicode.In(r, unicode.Cc, unicode.Cf):
		case isCJK(r):
			b.WriteByte(' ')
			b.WriteRune(r)
			b.WriteByte(' ')
		default:
			b.WriteRune(r)
		}
	}
	lower := strings.ToLower(b.String())
	var out strings.Builder
	for _, r := range norm.NFD.String(lower) {
		if !unicode.Is(unicode.Mn, r) {
			out.WriteRune(r)
		}
	}
	return out.String()
}

// preTokenize applies BertPreTokenizer: split on whitespace, and make every
// punctuation character its own token.
func preTokenize(s string) []string {
	var toks []string
	var cur strings.Builder
	flush := func() {
		if cur.Len() > 0 {
			toks = append(toks, cur.String())
			cur.Reset()
		}
	}
	for _, r := range s {
		switch {
		case unicode.IsSpace(r):
			flush()
		case isPunct(r):
			flush()
			toks = append(toks, string(r))
		default:
			cur.WriteRune(r)
		}
	}
	flush()
	return toks
}

func isPunct(r rune) bool {
	if (r >= 33 && r <= 47) || (r >= 58 && r <= 64) || (r >= 91 && r <= 96) || (r >= 123 && r <= 126) {
		return true
	}
	return unicode.IsPunct(r)
}

func isCJK(r rune) bool {
	return (r >= 0x4E00 && r <= 0x9FFF) || (r >= 0x3400 && r <= 0x4DBF) ||
		(r >= 0x20000 && r <= 0x2A6DF) || (r >= 0x2A700 && r <= 0x2B73F) ||
		(r >= 0x2B740 && r <= 0x2B81F) || (r >= 0x2B820 && r <= 0x2CEAF) ||
		(r >= 0xF900 && r <= 0xFAFF) || (r >= 0x2F800 && r <= 0x2FA1F)
}
