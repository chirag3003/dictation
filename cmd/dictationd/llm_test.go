package main

import (
	"context"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/chirag3003/dictation/internal/config"
	"github.com/chirag3003/dictation/internal/dictation"
	"github.com/chirag3003/dictation/internal/keystore"
	"github.com/chirag3003/dictation/internal/models"
	"github.com/chirag3003/dictation/internal/provider"
	"github.com/chirag3003/dictation/internal/provider/providertest"
)

type statuses struct {
	mu   sync.Mutex
	last string
}

func (s *statuses) set(st string) { s.mu.Lock(); s.last = st; s.mu.Unlock() }
func (s *statuses) get() string   { s.mu.Lock(); defer s.mu.Unlock(); return s.last }

func cloudCleanup(t *testing.T) (*llmCleanup, *providertest.Server, *statuses, config.Config) {
	t.Helper()
	fake := providertest.New(t)
	fake.SetKey("good")
	keys := keystore.NewFake()
	keys.Save("c-1", "good")
	st := &statuses{}
	l := &llmCleanup{store: models.Store{Root: t.TempDir()}, keys: keys, status: st.set}
	c := config.Default()
	c.CleanupLLM = true
	c.Providers = []provider.Provider{{ID: "c-1", Name: "Fake", Preset: provider.Custom, BaseURL: fake.URL + "/v1"}}
	c.CleanupMode, c.CleanupProvider, c.CleanupCloudModel = "cloud", "c-1", "small-chat"
	c.CloudConsent = []string{"c-1/cleanup"}
	return l, fake, st, c
}

func TestCloudCleanupRunsNoChildAndNoKeepAwake(t *testing.T) {
	l, fake, st, c := cloudCleanup(t)
	l.set(c)
	defer l.stop()
	if l.sup != nil {
		t.Fatal("a llama-server supervisor exists while Cleanup is Cloud")
	}
	if !strings.HasPrefix(st.get(), "ready") {
		t.Fatalf("status = %q", st.get())
	}
	l.setListening(true)
	run, deadline := l.prepare()
	if run == nil || deadline == nil || deadline("one two") != dictation.CloudCleanupDeadline {
		t.Fatal("no Cloud Cleanup prepared, or not with the Cloud deadline")
	}
	time.Sleep(1500 * time.Millisecond) // over a keep-awake period
	// Only the free warm-up (GET /models) may go out before release.
	for _, r := range fake.Requests() {
		if r.Method != "GET" || !strings.HasSuffix(r.Path, "/models") {
			t.Fatalf("%s %s reached the Provider while listening", r.Method, r.Path)
		}
	}
	l.setListening(false)

	fake.SetChatReply("Hello there, world.")
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if out, _, used := run(ctx, "hello there world"); out != "Hello there, world." || !used {
		t.Fatalf("text = %q, used %v", out, used)
	}
	var chats int
	for _, r := range fake.Requests() {
		if strings.HasSuffix(r.Path, "/chat/completions") && r.Key == "good" {
			chats++
		}
	}
	if chats != 1 {
		t.Fatalf("%d chat requests, want 1", chats)
	}
}

func TestCloudCleanupFailureGivesRulesAndShowsTheError(t *testing.T) {
	l, fake, st, c := cloudCleanup(t)
	l.set(c)
	defer l.stop()
	fake.Fail(401, "Incorrect API key")
	run, _ := l.prepare()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if out, _, used := run(ctx, "hello world"); out != "hello world" || used {
		t.Fatalf("text = %q, used %v", out, used)
	}
	if !strings.Contains(st.get(), "Incorrect API key") {
		t.Fatalf("status = %q", st.get())
	}
	fake.Fail(0, "")
	fake.SetChatReply("Hello world.")
	run, _ = l.prepare()
	run(ctx, "hello world")
	if !strings.HasPrefix(st.get(), "ready") {
		t.Fatalf("status after a success = %q", st.get())
	}
}

func TestCloudCleanupWithoutAKeyStaysRulesOnly(t *testing.T) {
	l, _, st, c := cloudCleanup(t)
	l.keys = keystore.NewFake()
	l.set(c)
	defer l.stop()
	if run, _ := l.prepare(); run != nil || l.sup != nil {
		t.Fatal("Cleanup ran without a key")
	}
	if !strings.Contains(st.get(), "key") {
		t.Fatalf("status = %q", st.get())
	}
}
