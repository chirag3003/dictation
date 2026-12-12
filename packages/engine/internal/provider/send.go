package provider

import (
	"bytes"
	"fmt"
	"io"
	"net/http"
)

// MaxAnswer bounds how much of a Provider's answer is read.
const MaxAnswer = 8 << 20

// Auth is how a request carries the user's key.
type Auth struct {
	Header, Value string // the header and its value
	Key           string // the raw key, redacted from error messages
}

// Bearer is "Authorization: Bearer <key>", the OpenAI-compatible auth.
func Bearer(key string) Auth { return Auth{"Authorization", "Bearer " + key, key} }

// SubscriptionKey is Sarvam's "api-subscription-key: <key>".
func SubscriptionKey(key string) Auth { return Auth{"api-subscription-key", key, key} }

// Send sets a's header on req, sends it with c (nil means
// http.DefaultClient) and returns the answer's body, read up to MaxAnswer.
// A failed answer is an *Error whose message never contains the key; a
// request that got no answer returns the client's error as is.
func Send(c *http.Client, req *http.Request, a Auth) ([]byte, error) {
	if c == nil {
		c = http.DefaultClient
	}
	req.Header.Set(a.Header, a.Value)
	resp, err := c.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(io.LimitReader(resp.Body, MaxAnswer))
	if err != nil {
		return nil, fmt.Errorf("reading the Provider's answer: %w", err)
	}
	if resp.StatusCode/100 != 2 {
		return nil, ErrorFrom(resp.StatusCode, a.Redact(b))
	}
	return b, nil
}

// Redact replaces a's key, raw or as "Bearer <key>", in b.
func (a Auth) Redact(b []byte) []byte {
	if a.Key == "" {
		return b
	}
	b = bytes.ReplaceAll(b, []byte("Bearer "+a.Key), []byte("Bearer [key]"))
	return bytes.ReplaceAll(b, []byte(a.Key), []byte("[key]"))
}
