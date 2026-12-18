// Command decideeval replays past prompts through the decision model to
// compare request formats and candidate cut-offs. It sends each prompt and
// its nearest skills to the configured System One provider, so it spends
// decision-model tokens: keep -n small.
//
//	go run ./internal/tools/decideeval -prompts prompts.txt -n 40
package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/ariroffe72/gavrio/internal/config"
	"github.com/ariroffe72/gavrio/internal/decide"
	"github.com/ariroffe72/gavrio/internal/embed"
)

type row struct {
	Prompt   string    `json:"prompt"`
	Names    []string  `json:"names"`
	Scores   []float32 `json:"scores"`
	Old      []float64 `json:"old"`
	New      []float64 `json:"new"`
	OldBytes int       `json:"old_bytes"`
	NewBytes int       `json:"new_bytes"`
}

func main() {
	file := flag.String("prompts", "", "file with one prompt per line")
	n := flag.Int("n", 40, "max prompts")
	k := flag.Int("k", 10, "candidates")
	flag.Parse()
	ctx := context.Background()
	cfg, err := config.Load()
	must(err)
	idx, err := embed.Load()
	must(err)
	emb, err := embed.NewEmbedder(ctx, idx.Model)
	must(err)
	defer emb.Close()

	f, err := os.Open(*file)
	must(err)
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 1<<20), 1<<20)
	enc := json.NewEncoder(os.Stdout)
	done := 0
	for sc.Scan() && done < *n {
		p := strings.TrimSpace(sc.Text())
		if p == "" {
			continue
		}
		vecs, err := emb.Embed(ctx, []string{p})
		must(err)
		hits, err := idx.Search(vecs[0], *k)
		must(err)
		var cands []decide.Candidate
		r := row{Prompt: p}
		for _, h := range hits {
			cands = append(cands, decide.Candidate{Name: h.Name, Description: h.Description})
			r.Names = append(r.Names, h.Name)
			r.Scores = append(r.Scores, h.Score)
		}
		r.Old, r.OldBytes = ask(ctx, cfg, decide.LegacyRequest(cfg.Model, p, cands), len(cands))
		r.New, r.NewBytes = ask(ctx, cfg, decide.Request(cfg.Model, p, cands), len(cands))
		must(enc.Encode(r))
		done++
	}
}

// ask returns each candidate's probability (-1 when missing) and the bytes
// sent and received.
func ask(ctx context.Context, cfg config.Config, req any, n int) ([]float64, int) {
	body, err := json.Marshal(req)
	must(err)
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	hr, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(cfg.BaseURL, "/")+"/systemone", bytes.NewReader(body))
	must(err)
	hr.Header.Set("Content-Type", "application/json")
	hr.Header.Set("Authorization", "Bearer "+cfg.APIKey)
	resp, err := http.DefaultClient.Do(hr)
	must(err)
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	var out struct {
		Answers map[string]struct {
			Noul *float64 `json:"noul"`
		} `json:"answers"`
	}
	_ = json.Unmarshal(raw, &out)
	ps := make([]float64, n)
	for i := range ps {
		ps[i] = -1
		if a, ok := out.Answers[fmt.Sprintf("skill_%d", i)]; ok && a.Noul != nil {
			ps[i] = *a.Noul
		}
	}
	return ps, len(body) + len(raw)
}

func must(err error) {
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
