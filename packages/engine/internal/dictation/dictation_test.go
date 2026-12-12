package dictation_test

import (
	"context"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/chirag3003/dictation/internal/dictation"
)

func TestDictationShowsLiveTextThenTranscript(t *testing.T) {
	var mu sync.Mutex
	var live []string
	d := dictation.Begin(&fakeEngine{}, dictation.Options{
		OnLiveText: func(s string) {
			mu.Lock()
			live = append(live, s)
			mu.Unlock()
		},
	})
	for i := 0; i < 3; i++ {
		d.Feed(chunk())
	}
	d.Feed(make([]float32, 800)) // half a word still being spoken
	res, _ := d.Stop()

	if res.Transcript != "word word word word" {
		t.Fatalf("Transcript = %q", res.Transcript)
	}
	mu.Lock()
	defer mu.Unlock()
	want := []string{"word", "word word", "word word word"}
	if len(live) != len(want) {
		t.Fatalf("Live text = %q, want %q", live, want)
	}
	for i := range want {
		if live[i] != want[i] {
			t.Fatalf("Live text = %q, want %q", live, want)
		}
	}
}

func TestStopKeepsTrailingAudioAndReportsTimings(t *testing.T) {
	d := dictation.Begin(&fakeEngine{}, dictation.Options{TrailingAudio: 60 * time.Millisecond})
	d.Feed(chunk())
	go func() {
		time.Sleep(20 * time.Millisecond)
		d.Feed(chunk()) // a word that arrives just after release
	}()
	res, _ := d.Stop()

	if res.Transcript != "word word" {
		t.Fatalf("Transcript = %q, want trailing word included", res.Transcript)
	}
	if res.Timings.ReleaseToText < 60*time.Millisecond {
		t.Fatalf("ReleaseToText = %v, want at least the trailing window", res.Timings.ReleaseToText)
	}
	if len(res.Timings.ChunkDecodes) != 2 {
		t.Fatalf("ChunkDecodes has %d entries, want 2", len(res.Timings.ChunkDecodes))
	}
	if res.Audio != 200*time.Millisecond {
		t.Fatalf("Audio = %v, want 200ms", res.Audio)
	}
	if res.Model != "fake" {
		t.Fatalf("Model = %q", res.Model)
	}
}

func TestAudioAfterStopIsDropped(t *testing.T) {
	d := dictation.Begin(&fakeEngine{}, dictation.Options{})
	d.Feed(chunk())
	res, _ := d.Stop()
	d.Feed(chunk()) // must not panic or change anything
	if res.Transcript != "word" {
		t.Fatalf("Transcript = %q", res.Transcript)
	}
}

func TestStopRunsLLMCleanupOnRulesTextWithinDeadline(t *testing.T) {
	var gotRules string
	var left time.Duration
	d := dictation.Begin(&fakeEngine{}, dictation.Options{
		LLMCleanup: func(ctx context.Context, rules string) (string, string, bool) {
			gotRules = rules
			dl, ok := ctx.Deadline()
			if !ok {
				t.Error("LLM Cleanup has no deadline")
			}
			left = time.Until(dl)
			return "Words, words.", "Default", true
		},
	})
	d.Feed(chunk())
	d.Feed(chunk())
	res, _ := d.Stop()
	if gotRules != "Word word." {
		t.Fatalf("LLM got %q, want the rules-only text", gotRules)
	}
	if res.Text != "Words, words." || res.Style != "Default" {
		t.Fatalf("Text = %q", res.Text)
	}
	if left <= 0 || left > dictation.CleanupDeadline {
		t.Fatalf("deadline %v from now, want within %v of release", left, dictation.CleanupDeadline)
	}
}

func TestCleanupDeadlineScalesWithLengthUpToACap(t *testing.T) {
	words := func(n int) string { return strings.TrimSpace(strings.Repeat("word ", n)) }
	cases := []struct {
		n    int
		want time.Duration
	}{
		{5, 800 * time.Millisecond},
		{15, 800 * time.Millisecond},
		{35, 800*time.Millisecond + 20*40*time.Millisecond},
		{500, 4 * time.Second},
	}
	for _, c := range cases {
		if got := dictation.CleanupDeadlineFor(words(c.n)); got != c.want {
			t.Errorf("%d words: %v, want %v", c.n, got, c.want)
		}
	}
}

func TestResultCarriesLanguageAndSkipsEnglishRulesForOthers(t *testing.T) {
	d := dictation.Begin(&langEngine{lang: "es"}, dictation.Options{})
	d.Feed(chunk())
	d.Feed(chunk())
	res, _ := d.Stop()
	if res.Language != "es" || res.Text != "word word" {
		t.Fatalf("Language %q, Text %q", res.Language, res.Text)
	}
	d = dictation.Begin(&fakeEngine{}, dictation.Options{})
	d.Feed(chunk())
	if res, _ := d.Stop(); res.Language != "" || res.Text != "Word." {
		t.Fatalf("unknown language: %q %q", res.Language, res.Text)
	}
}

func TestCloudCleanupDeadlineScalesWithLengthUpToACap(t *testing.T) {
	words := func(n int) string { return strings.TrimSpace(strings.Repeat("word ", n)) }
	cases := []struct {
		n    int
		want time.Duration
	}{
		{5, 3 * time.Second},
		{15, 3 * time.Second},
		{35, 3*time.Second + 20*60*time.Millisecond},
		{500, 10 * time.Second},
	}
	for _, c := range cases {
		if got := dictation.CloudCleanupDeadlineFor(words(c.n)); got != c.want {
			t.Errorf("%d words: %v, want %v", c.n, got, c.want)
		}
	}
}

func TestLLMCleanupUsesTheGivenDeadline(t *testing.T) {
	var left time.Duration
	d := dictation.Begin(&fakeEngine{}, dictation.Options{
		CleanupDeadline: dictation.CloudCleanupDeadlineFor,
		LLMCleanup: func(ctx context.Context, rules string) (string, string, bool) {
			dl, _ := ctx.Deadline()
			left = time.Until(dl)
			return rules, "", false
		},
	})
	d.Feed(chunk())
	d.Stop()
	if left <= 2*time.Second || left > 3*time.Second {
		t.Fatalf("deadline %v from now, want the Cloud one", left)
	}
}
