package cloud

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/chirag3003/dictation/internal/cleanup/eval"
	"github.com/chirag3003/dictation/internal/provider"
)

func TestReasoningSwitchSentAndDroppedWhenRefused(t *testing.T) {
	var bodies []map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		var m map[string]any
		json.Unmarshal(b, &m)
		bodies = append(bodies, m)
		if _, ok := m["chat_template_kwargs"]; ok {
			http.Error(w, `{"error":{"message":"unknown field"}}`, http.StatusBadRequest)
			return
		}
		w.Write([]byte(`{"choices":[{"message":{"content":"Hi."},"finish_reason":"stop"}]}`))
	}))
	defer srv.Close()
	c := Completer{Provider: provider.Provider{ID: "t-refuse", Preset: provider.Custom, BaseURL: srv.URL}, Key: "k", Model: "m"}
	msgs := []eval.Message{{Role: "user", Content: "hi"}}
	for i := 0; i < 2; i++ {
		if out, err := c.Complete(context.Background(), msgs); err != nil || out != "Hi." {
			t.Fatalf("Complete = %q, %v", out, err)
		}
	}
	// Asked with the switch, refused, asked without; then never with it again.
	if len(bodies) != 3 {
		t.Fatalf("%d requests, want 3", len(bodies))
	}
	if _, ok := bodies[0]["chat_template_kwargs"]; !ok {
		t.Error("first request did not turn thinking off")
	}
	if _, ok := bodies[2]["chat_template_kwargs"]; ok {
		t.Error("switch sent again after the model refused it")
	}
}

func TestNoReasoningPerPreset(t *testing.T) {
	for _, tc := range []struct {
		preset provider.PresetID
		model  string
		want   bool
	}{
		{provider.OpenAI, "gpt-5-mini", true},
		{provider.OpenAI, "gpt-4.1-mini", false},
		{provider.Groq, "qwen/qwen3-32b", true},
		{provider.Groq, "llama-3.3-70b-versatile", false},
		{provider.OpenRouter, "anything", true},
	} {
		if got := noReasoning(provider.Provider{Preset: tc.preset}, tc.model) != nil; got != tc.want {
			t.Errorf("%s %s: switch %v, want %v", tc.preset, tc.model, got, tc.want)
		}
	}
}
