package eval_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/chirag3003/dictation/internal/cleanup/eval"
)

func TestReportRanksModelsAndFlagsThePick(t *testing.T) {
	md := eval.Report([]eval.Result{
		{Model: "small", Cases: 10, Correct: 6, Accuracy: 0.6, P50: 80 * time.Millisecond},
		{Model: "big", Cases: 10, Correct: 9, Accuracy: 0.9, MeanDivergence: 0.05, MaxDivergence: 0.2, FellBack: 1, P50: 300 * time.Millisecond, Failures: []string{"list"}},
	}, 0.3, 0.8)
	for _, want := range []string{
		"| big | 9/10 (90%) | 0.05 | 0.20 | 1 | 300ms |",
		"| small | 6/10 (60%) |",
		"Default pick: big",
		"big: list",
	} {
		if !strings.Contains(md, want) {
			t.Errorf("report missing %q:\n%s", want, md)
		}
	}
	if strings.Index(md, "| big") > strings.Index(md, "| small") {
		t.Errorf("big should rank above small:\n%s", md)
	}
}

func TestReportSaysFineTuneWhenNoModelPasses(t *testing.T) {
	md := eval.Report([]eval.Result{{Model: "small", Cases: 10, Correct: 6, Accuracy: 0.6}}, 0.3, 0.8)
	if !strings.Contains(md, "No model reaches 80%") {
		t.Errorf("want fine-tune note:\n%s", md)
	}
}

func TestBundledCasesLoad(t *testing.T) {
	cases, err := eval.Cases()
	if err != nil || len(cases) < 10 {
		t.Fatalf("Cases() = %d cases, %v", len(cases), err)
	}
	for _, c := range cases {
		if c.Name == "" || c.Transcript == "" || c.Cleanup == "" {
			t.Errorf("incomplete case %+v", c)
		}
	}
}

func TestServerCompleterUsesChatCompletions(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Messages    []struct{ Content string } `json:"messages"`
			Temperature float64                    `json:"temperature"`
		}
		if r.URL.Path != "/v1/chat/completions" || json.NewDecoder(r.Body).Decode(&req) != nil || req.Messages[0].Content != "hi" {
			http.Error(w, "bad", 400)
			return
		}
		w.Write([]byte(`{"choices":[{"message":{"content":"  Hello.\n"}}]}`))
	}))
	defer srv.Close()
	c := eval.ServerCompleter{URL: func(context.Context) (string, error) { return srv.URL, nil }}
	got, err := c.Complete(context.Background(), "hi")
	if err != nil || got != "Hello." {
		t.Fatalf("Complete = %q, %v", got, err)
	}
}
