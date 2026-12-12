package eval

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"strings"
)

// ServerCompleter asks a llama-server child through its OpenAI-compatible
// chat endpoint, greedily (temperature 0) so runs are repeatable.
type ServerCompleter struct {
	URL       func(context.Context) (string, error) // e.g. Supervisor.Ensure
	MaxTokens int                                   // default 2048
	Client    *http.Client                          // nil means http.DefaultClient
}

// Complete posts msgs as the chat and returns the reply.
func (s ServerCompleter) Complete(ctx context.Context, msgs []Message) (string, error) {
	base, err := s.URL(ctx)
	if err != nil {
		return "", err
	}
	maxTok := s.MaxTokens
	if maxTok == 0 {
		maxTok = answerBudget(msgs)
	}
	body, _ := json.Marshal(map[string]any{
		"messages":    msgs,
		"temperature": 0,
		"max_tokens":  maxTok,
		// Thinking models (Qwen3.x) otherwise reason before answering,
		// which blows the Cleanup deadline and leaves content empty.
		"chat_template_kwargs": map[string]any{"enable_thinking": false},
	})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, base+"/v1/chat/completions", bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	client := s.Client
	if client == nil {
		client = http.DefaultClient
	}
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("eval: llama-server: %s", resp.Status)
	}
	var out struct {
		Choices []struct {
			Message      struct{ Content string } `json:"message"`
			FinishReason string                   `json:"finish_reason"`
		} `json:"choices"`
		Timings struct {
			PromptN     int     `json:"prompt_n"`
			PromptMs    float64 `json:"prompt_ms"`
			PredictedN  int     `json:"predicted_n"`
			PredictedMs float64 `json:"predicted_ms"`
			CacheN      int     `json:"cache_n"`
		} `json:"timings"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return "", err
	}
	if t := out.Timings; t.PromptN+t.PredictedN > 0 {
		// Shows whether the Style's prefix came from the cache (cache_n)
		// and the generation rate.
		log.Printf("llama-server: prompt %d tokens in %.0f ms (%d cached), %d generated in %.0f ms",
			t.PromptN, t.PromptMs, t.CacheN, t.PredictedN, t.PredictedMs)
	}
	if len(out.Choices) == 0 {
		return "", fmt.Errorf("eval: llama-server returned no choices")
	}
	if out.Choices[0].FinishReason == "length" {
		// A cut-off answer drops the end of what was said; a length-only
		// guard (with Rewrites) would not notice.
		return "", fmt.Errorf("eval: answer cut off at %d tokens", maxTok)
	}
	return strings.TrimSpace(out.Choices[0].Message.Content), nil
}

// answerBudget bounds the answer to about three tokens per word of the
// text to clean plus room for list markers, so a runaway answer frees the
// GPU early instead of running to the deadline. A cut-off answer is an
// error, so the bound is generous.
func answerBudget(msgs []Message) int {
	if len(msgs) == 0 {
		return 2048
	}
	n := 3*len(strings.Fields(msgs[len(msgs)-1].Content)) + 64
	return min(n, 2048)
}
