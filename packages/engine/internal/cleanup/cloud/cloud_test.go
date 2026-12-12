package cloud_test

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/chirag3003/dictation/internal/cleanup/cloud"
	"github.com/chirag3003/dictation/internal/cleanup/eval"
	"github.com/chirag3003/dictation/internal/cleanup/guard"
	"github.com/chirag3003/dictation/internal/provider"
	"github.com/chirag3003/dictation/internal/provider/providertest"
)

func completer(fake *providertest.Server) cloud.Completer {
	return cloud.Completer{
		Provider: provider.Provider{ID: "c-1", Preset: provider.Custom, BaseURL: fake.URL + "/v1"},
		Key:      "good", Model: "small-chat",
	}
}

func TestCloudCleanupSendsTheStylePromptWithBearerAuthThroughTheGuard(t *testing.T) {
	fake := providertest.New(t)
	fake.SetKey("good")
	fake.SetChatReply("Hello there, world.")
	g := guard.Guard{Model: completer(fake)}
	o := eval.PromptOptions{Formatting: false}
	out, v, err := g.CleanWith(context.Background(), "hello there world", o)
	if v != guard.Accepted || out != "Hello there, world." || err != nil {
		t.Fatalf("CleanWith = %q, %v, %v", out, v, err)
	}
	reqs := fake.Requests()
	if len(reqs) != 1 || reqs[0].Path != "/v1/chat/completions" || reqs[0].Key != "good" {
		t.Fatalf("requests = %+v", reqs)
	}
	var body struct {
		Model    string         `json:"model"`
		Messages []eval.Message `json:"messages"`
	}
	json.Unmarshal(reqs[0].Body, &body)
	want := eval.PromptFor("hello there world", o)
	if body.Model != "small-chat" || len(body.Messages) != len(want) || body.Messages[0] != want[0] {
		t.Fatalf("body = %s", reqs[0].Body)
	}

	fake.SetChatReply("Something else entirely, I made it up.")
	if out, v, _ := g.CleanWith(context.Background(), "hello there world", o); v == guard.Accepted || out != "hello there world" {
		t.Fatalf("diverging answer: %q, %v", out, v)
	}
}

func TestCloudCleanupFallsBackToRulesOnFailure(t *testing.T) {
	for _, st := range []int{401, 403, 429, 500} {
		fake := providertest.New(t)
		fake.Fail(st, "nope")
		out, v, err := guard.Guard{Model: completer(fake)}.Clean(context.Background(), "hello world")
		var pe *provider.Error
		if out != "hello world" || v != guard.Failed || !errors.As(err, &pe) || pe.Status != st {
			t.Fatalf("%d: %q, %v, %v", st, out, v, err)
		}
	}
	fake := providertest.New(t)
	fake.Stall(true)
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	out, v, _ := guard.Guard{Model: completer(fake)}.Clean(ctx, "hello world")
	if out != "hello world" || v != guard.Failed {
		t.Fatalf("stalled: %q, %v", out, v)
	}
}

func TestCloudCleanupErrorNeverShowsTheKey(t *testing.T) {
	fake := providertest.New(t)
	fake.Fail(400, "Incorrect API key provided: good. Header was Bearer good")
	_, err := completer(fake).Complete(context.Background(), nil)
	if err == nil || strings.Contains(err.Error(), "good") {
		t.Fatalf("err = %v", err)
	}
}
