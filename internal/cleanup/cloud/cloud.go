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
	"net/http"
	"strings"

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
	body, _ := json.Marshal(map[string]any{
		"model":       c.Model,
		"messages":    msgs,
		"temperature": 0,
	})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.Provider.BaseURL+"/chat/completions", bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	b, err := provider.Send(c.HTTP, req, provider.Bearer(c.Key))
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
