package embed

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestWordPiece(t *testing.T) {
	vocab := []string{"[PAD]", "[UNK]", "make", "a", "chart", "cafe", "!", ",", "q", "##4", "git", "##hub", "/", "日"}
	path := filepath.Join(t.TempDir(), "vocab.txt")
	if err := os.WriteFile(path, []byte(strings.Join(vocab, "\n")+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	wp, err := loadWordPiece(path)
	if err != nil {
		t.Fatal(err)
	}
	id := func(toks ...string) []int32 {
		var out []int32
		for _, tok := range toks {
			out = append(out, wp.vocab[tok])
		}
		return out
	}
	cases := []struct {
		in   string
		want []int32
	}{
		// lowercase, accents stripped, punctuation split, unknown words dropped
		{"Make a CHART, Café!", id("make", "a", "chart", ",", "cafe", "!")},
		{"q4 GitHub/zzz", id("q", "##4", "git", "##hub", "/")},
		{"日本", id("日")},
		{"", nil},
	}
	for _, c := range cases {
		if got := wp.ids(c.in, maxTokens); !reflect.DeepEqual(got, c.want) {
			t.Errorf("ids(%q) = %v, want %v", c.in, got, c.want)
		}
	}
	if got := wp.ids("a a a a", 2); len(got) != 2 {
		t.Errorf("max tokens: got %d ids, want 2", len(got))
	}
}

func TestNormalize(t *testing.T) {
	v := Normalize([]float32{3, 4})
	if v[0] != 0.6 || v[1] != 0.8 {
		t.Errorf("Normalize = %v", v)
	}
	if z := Normalize([]float32{0, 0}); z[0] != 0 || z[1] != 0 {
		t.Errorf("Normalize(0) = %v", z)
	}
}
