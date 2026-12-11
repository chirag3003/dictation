package provider

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"
	"time"
)

// Error kinds a Provider's failure can be classified as.
var (
	ErrRejectedKey = errors.New("the Provider rejected the key")
	ErrRateLimited = errors.New("the Provider is rate limiting requests")
)

// Error is a Provider's own error answer.
type Error struct {
	Status  int
	Message string // the Provider's message, or its body
}

func (e *Error) Error() string {
	if e.Message == "" {
		return fmt.Sprintf("the Provider answered %d %s", e.Status, http.StatusText(e.Status))
	}
	return fmt.Sprintf("the Provider answered %d: %s", e.Status, e.Message)
}

// Is classifies 401/403 as ErrRejectedKey and 429 as ErrRateLimited.
func (e *Error) Is(target error) bool {
	switch target {
	case ErrRejectedKey:
		return e.Status == http.StatusUnauthorized || e.Status == http.StatusForbidden
	case ErrRateLimited:
		return e.Status == http.StatusTooManyRequests
	}
	return false
}

// Client talks to Providers. Its calls never cost money: they only list
// models.
type Client struct {
	// HTTP is the client used; nil means one with a 15 s timeout.
	HTTP *http.Client
}

func (c Client) http() *http.Client {
	if c.HTTP != nil {
		return c.HTTP
	}
	return &http.Client{Timeout: 15 * time.Second}
}

// CheckKey checks key by listing the Provider's models, which is free. On
// OpenRouter, whose model list answers without a key, it lists the models
// for the key instead.
func (c Client) CheckKey(ctx context.Context, p Provider, key string) error {
	path := "/models"
	if p.Preset == OpenRouter {
		path = "/models/user"
	}
	_, err := c.models(ctx, p.BaseURL+path, key)
	return err
}

// ListModels lists the model IDs the Provider offers for stage, sorted.
// Speech on OpenRouter uses its transcription model list; speech on
// Sarvam is its one speech-to-text model; speech elsewhere keeps the IDs
// that look like speech models (whisper, transcribe), or all of them when
// none do.
func (c Client) ListModels(ctx context.Context, p Provider, key string, stage Stage) ([]string, error) {
	if stage == Speech && p.SpeechFormat == FormatSarvam {
		return []string{sarvamSpeechModel}, nil
	}
	path := "/models"
	if stage == Speech && p.Preset == OpenRouter {
		path = "/audio/transcriptions/models"
	}
	ids, err := c.models(ctx, p.BaseURL+path, key)
	if err != nil {
		return nil, err
	}
	if stage == Speech && p.Preset != OpenRouter {
		var speech []string
		for _, id := range ids {
			l := strings.ToLower(id)
			if strings.Contains(l, "whisper") || strings.Contains(l, "transcribe") {
				speech = append(speech, id)
			}
		}
		if len(speech) > 0 {
			ids = speech
		}
	}
	slices.Sort(ids)
	return ids, nil
}

func (c Client) models(ctx context.Context, url, key string) ([]string, error) {
	req, err := http.NewRequestWithContext(ctx, "GET", url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+key)
	resp, err := c.http().Do(req)
	if err != nil {
		return nil, fmt.Errorf("couldn't reach the Provider: %w", err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return nil, fmt.Errorf("reading the Provider's answer: %w", err)
	}
	if resp.StatusCode/100 != 2 {
		return nil, ErrorFrom(resp.StatusCode, body)
	}
	var list struct {
		Data []struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &list); err != nil {
		return nil, fmt.Errorf("the Provider's model list is not JSON: %w", err)
	}
	ids := []string{}
	for _, m := range list.Data {
		if m.ID != "" {
			ids = append(ids, m.ID)
		}
	}
	return ids, nil
}

// ErrorFrom builds an *Error from a failed answer, taking the message
// from {"error":{"message"}}, {"error":"…"}, {"message"} or {"detail"},
// else the body itself.
func ErrorFrom(status int, body []byte) *Error {
	var v struct {
		Error   json.RawMessage `json:"error"`
		Message string          `json:"message"`
		Detail  any             `json:"detail"`
	}
	msg := ""
	if json.Unmarshal(body, &v) == nil {
		var obj struct {
			Message string `json:"message"`
		}
		var s string
		switch {
		case json.Unmarshal(v.Error, &obj) == nil && obj.Message != "":
			msg = obj.Message
		case json.Unmarshal(v.Error, &s) == nil && s != "":
			msg = s
		case v.Message != "":
			msg = v.Message
		case v.Detail != nil:
			msg = fmt.Sprint(v.Detail)
		}
	}
	if msg == "" {
		msg = strings.TrimSpace(string(body))
		if len(msg) > 300 {
			msg = msg[:300] + "…"
		}
	}
	return &Error{Status: status, Message: msg}
}
