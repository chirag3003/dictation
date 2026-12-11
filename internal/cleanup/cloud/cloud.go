// Package cloud runs the Cleanup model on a Provider (ADR 0007): the same
// Style prompts as Local, sent to the Provider's OpenAI-compatible chat
// completions with the user's key. Its answers go through the same
// divergence guard (guard.Guard's Model).
package cloud

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"

	"github.com/chirag3003/dictation/internal/cleanup/eval"
	"github.com/chirag3003/dictation/internal/provider"
)

// Completer asks a Provider's model; it is a guard.Model.
type Completer struct {
	Provider provider.Provider
	Key      string
	Model    string
	// HTTP is the client used; nil means http.DefaultClient. The
	// Dictation's deadline bounds each request.
	HTTP *http.Client
}

// Complete posts msgs to {base}/chat/completions and returns the reply.
// A failed answer is a *provider.Error.
func (c Completer) Complete(ctx context.Context, msgs []eval.Message) (string, error) {
	key := c.Provider.ID + "\x00" + c.Model
	_, wasRefused := refused.Load(key)
	b, err := c.send(ctx, msgs, true)
	var pe *provider.Error
	if errors.As(err, &pe) && pe.Status == http.StatusBadRequest && !wasRefused && noReasoning(c.Provider, c.Model) != nil {
		// The model refused the switch that turns reasoning off: ask again
		// without it, and stop sending it to this model.
		refused.Store(key, true)
		b, err = c.send(ctx, msgs, false)
	}
	if err != nil {
		var pe *provider.Error
		if errors.As(err, &pe) {
			return "", pe
		}
		return "", fmt.Errorf("couldn't reach %s: %w", c.Provider.Name, err)
	}
	var out struct {
		Choices []struct {
			Message      struct{ Content string } `json:"message"`
			FinishReason string                   `json:"finish_reason"`
		} `json:"choices"`
	}
	if err := json.Unmarshal(b, &out); err != nil {
		return "", fmt.Errorf("the Provider's answer is not JSON: %w", err)
	}
	if len(out.Choices) == 0 {
		return "", errors.New("the Provider returned no answer")
	}
	if out.Choices[0].FinishReason == "length" {
		return "", errors.New("the Provider's answer was cut off")
	}
	return strings.TrimSpace(out.Choices[0].Message.Content), nil
}

// Warm opens a connection to the Provider ahead of a Complete, with a free
// request (listing models), so the Cleanup at release reuses it. Errors
// are ignored: Complete reports its own.
func (c Completer) Warm(ctx context.Context) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.Provider.BaseURL+"/models", nil)
	if err != nil {
		return
	}
	req.Header.Set("Authorization", "Bearer "+c.Key)
	client := c.HTTP
	if client == nil {
		client = http.DefaultClient
	}
	resp, err := client.Do(req)
	if err != nil {
		return
	}
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, provider.MaxAnswer))
	resp.Body.Close()
}

// refused holds "provider ID\x00model" for models that answered 400 to the
// reasoning switch.
var refused sync.Map

func (c Completer) send(ctx context.Context, msgs []eval.Message, reasoningOff bool) ([]byte, error) {
	req := map[string]any{
		"model":       c.Model,
		"messages":    msgs,
		"temperature": 0,
	}
	if _, no := refused.Load(c.Provider.ID + "\x00" + c.Model); reasoningOff && !no {
		for k, v := range noReasoning(c.Provider, c.Model) {
			req[k] = v
		}
	}
	body, _ := json.Marshal(req)
	r, err := http.NewRequestWithContext(ctx, http.MethodPost, c.Provider.BaseURL+"/chat/completions", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	r.Header.Set("Content-Type", "application/json")
	return provider.Send(c.HTTP, r, provider.Bearer(c.Key))
}

// noReasoning is the request fields that keep model from reasoning before
// it answers, which would blow the Cleanup deadline; nil when model does
// not reason or the Provider has no such switch. A model that refuses
// them is asked again without (see Complete).
func noReasoning(p provider.Provider, model string) map[string]any {
	m := strings.ToLower(model)
	if i := strings.LastIndex(m, "/"); i >= 0 {
		m = m[i+1:]
	}
	switch p.Preset {
	case provider.OpenRouter:
		// OpenRouter normalizes this for every model and ignores it for
		// models that do not reason.
		return map[string]any{"reasoning": map[string]any{"enabled": false}}
	case provider.OpenAI:
		switch {
		case m == "gpt-5" || strings.HasPrefix(m, "gpt-5-"):
			return map[string]any{"reasoning_effort": "minimal"} // gpt-5 has no "none"
		case strings.HasPrefix(m, "gpt-5."):
			return map[string]any{"reasoning_effort": "none"}
		case strings.HasPrefix(m, "o1") || strings.HasPrefix(m, "o3") || strings.HasPrefix(m, "o4"):
			return map[string]any{"reasoning_effort": "low"} // cannot be turned off
		}
	case provider.Groq:
		switch {
		case strings.Contains(m, "qwen3"):
			return map[string]any{"reasoning_effort": "none"}
		case strings.Contains(m, "gpt-oss"):
			return map[string]any{"reasoning_effort": "low"}
		}
	case provider.Custom:
		// llama.cpp, vLLM and SGLang servers read this for thinking models.
		return map[string]any{"chat_template_kwargs": map[string]any{"enable_thinking": false}}
	}
	return nil
}
