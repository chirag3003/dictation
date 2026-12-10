package eval

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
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
		maxTok = 2048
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
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return "", err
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
