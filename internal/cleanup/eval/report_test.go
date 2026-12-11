package eval_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/chirag3003/dictation/internal/cleanup/eval"
	"github.com/chirag3003/dictation/internal/style"
)

func TestReportRanksModelsAndFlagsThePick(t *testing.T) {
	md := eval.Report([]eval.Result{
		{Model: "small", Cases: 10, Correct: 6, Accuracy: 0.6, P50: 80 * time.Millisecond},
		{Model: "big", Cases: 10, Correct: 9, Accuracy: 0.9, MeanDivergence: 0.05, MaxDivergence: 0.2, FellBack: 1, P50: 300 * time.Millisecond, Failures: []string{"list"}},
	}, 0.3, 0.8)
	for _, want := range []string{
		"| big | 9/10 (90.0%) | 0.05 | 0.20 | 1 | 300ms |",
		"| small | 6/10 (60.0%) |",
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
	if err != nil || len(cases) < 240 {
		t.Fatalf("Cases() = %d cases, %v", len(cases), err)
	}
	seen := make(map[string]bool)
	for _, c := range cases {
		if seen[c.Name] {
			t.Errorf("duplicate case %q", c.Name)
		}
		seen[c.Name] = true
		if _, ok := style.Builtin(c.Style); c.Style != "" && !ok {
			t.Errorf("unknown Style %q", c.Style)
		}
		if c.Name == "" || c.Transcript == "" || c.Cleanup == "" {
			t.Errorf("incomplete case %+v", c)
		}
	}
}

func TestServerCompleterPostsTheChatMessages(t *testing.T) {
	var req struct {
		Messages           []eval.Message `json:"messages"`
		Temperature        *float64       `json:"temperature"`
		MaxTokens          int            `json:"max_tokens"`
		ChatTemplateKwargs struct {
			EnableThinking *bool `json:"enable_thinking"`
		} `json:"chat_template_kwargs"`
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/chat/completions" || json.NewDecoder(r.Body).Decode(&req) != nil {
			http.Error(w, "bad", 400)
			return
		}
		w.Write([]byte(`{"choices":[{"message":{"content":"  Hello.\n"}}]}`))
	}))
	defer srv.Close()
	c := eval.ServerCompleter{URL: func(context.Context) (string, error) { return srv.URL, nil }}
	sent := []eval.Message{
		{Role: "system", Content: "Be terse."},
		{Role: "user", Content: "hi"},
		{Role: "assistant", Content: "Hi."},
		{Role: "user", Content: "hello"},
	}
	got, err := c.Complete(context.Background(), sent)
	if err != nil || got != "Hello." {
		t.Fatalf("Complete = %q, %v", got, err)
	}
	if !slices.Equal(req.Messages, sent) {
		t.Errorf("posted messages %+v, want %+v", req.Messages, sent)
	}
	if req.Temperature == nil || *req.Temperature != 0 || req.MaxTokens != 3*1+64 {
		t.Errorf("temperature %v, max_tokens %d; want 0 and 67 (3 per word + 64)", req.Temperature, req.MaxTokens)
	}
	if e := req.ChatTemplateKwargs.EnableThinking; e == nil || *e {
		t.Errorf("enable_thinking = %v, want false", e)
	}
}

func TestServerCompleterRefusesAnAnswerCutOffAtMaxTokens(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"choices":[{"message":{"content":"The first half of a long"},"finish_reason":"length"}]}`))
	}))
	defer srv.Close()
	c := eval.ServerCompleter{URL: func(context.Context) (string, error) { return srv.URL, nil }}
	if got, err := c.Complete(context.Background(), []eval.Message{{Role: "user", Content: "x"}}); err == nil {
		t.Fatalf("Complete = %q, nil; want an error for a cut-off answer", got)
	}
}
