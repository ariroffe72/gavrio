package decide

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/ariroffe72/gavrio/internal/config"
)

func TestChooseSystemOne(t *testing.T) {
	cands := []Candidate{{Name: "a", Description: "A"}, {Name: "b"}, {Name: "c"}, {Name: "d"}, {Name: "e"}}
	var got request
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/systemone" || r.Method != http.MethodPost {
			t.Errorf("got %s %s, want POST /v1/systemone", r.Method, r.URL.Path)
		}
		if r.Header.Get("Authorization") != "Bearer k" {
			t.Errorf("auth header %q", r.Header.Get("Authorization"))
		}
		_ = json.NewDecoder(r.Body).Decode(&got)
		_, _ = w.Write([]byte(`{"model":"jev-1.13","answers":{
			"skill_0":{"type":"noul","noul":0.91},
			"skill_1":{"type":"noul","noul":0.55},
			"skill_2":{"type":"noul","noul":0.20},
			"skill_3":{"type":"noul","noul":0.70},
			"skill_4":{"type":"refusal"}
		},"usage":{"input_tokens":10,"output_tokens":1}}`))
	}))
	defer srv.Close()

	cfg := config.Default() // threshold 0.5, max 3
	cfg.BaseURL = srv.URL + "/v1/"
	cfg.APIKey = "k"
	choices, used, err := Choose(context.Background(), cfg, "do the thing", cands)
	if used <= 0 {
		t.Errorf("decision tokens = %d, want > 0", used)
	}
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"a", "d", "b"}
	if len(choices) != len(want) {
		t.Fatalf("got %+v, want %v", choices, want)
	}
	for i, w := range want {
		if choices[i].Name != w {
			t.Fatalf("got %+v, want order %v", choices, want)
		}
	}
	if got.Model != cfg.Model || !strings.HasSuffix(got.State, "\n\ndo the thing") || len(got.Questions) != 5 || got.Questions["skill_0"].Type != "noul" {
		t.Fatalf("bad request body: %+v", got)
	}
}

func TestRequestClipsLongDescriptions(t *testing.T) {
	long := strings.Repeat("word ", 200)
	req := buildRequest("m", "p", []Candidate{{Name: "x", Description: long}})
	in := req.Questions["skill_0"].Instructions
	if len(in) > descLimit+100 || !strings.HasSuffix(in, "…") {
		t.Fatalf("description not clipped: %d bytes", len(in))
	}
}

func TestPickNoSkill(t *testing.T) {
	low := 0.1
	out := response{Answers: map[string]answer{"skill_0": {Type: "noul", Noul: &low}}}
	if got := pick(out, []Candidate{{Name: "a"}}, config.Default()); len(got) != 0 {
		t.Fatalf("want no skill, got %+v", got)
	}
}
