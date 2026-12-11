// Package dictation runs Dictations: it feeds captured audio to a speech
// recognition stream, reports Live text, and times each step.
package dictation

import (
	"context"
	"strings"
	"sync"
	"time"

	"github.com/chirag3003/dictation/internal/cleanup"
	"github.com/chirag3003/dictation/internal/stt"
)

// Options configure one Dictation.
type Options struct {
	// OnLiveText is called from the decode goroutine whenever the Live text
	// changes.
	OnLiveText func(string)
	// TrailingAudio is how long audio is still accepted after Stop, to catch
	// a word still being spoken.
	TrailingAudio time.Duration
	// LLMCleanup, if set, runs the optional LLM pass of Cleanup.
	LLMCleanup LLMCleanup
	// CleanupDeadline is LLMCleanup's release-to-text bound; nil means
	// CleanupDeadlineFor, the Local one.
	CleanupDeadline Deadline
	// SpeechCloud and CleanupCloud name the stages that go to the Cloud, as
	// "Provider · model"; empty is Local. They end up in the Result.
	SpeechCloud, CleanupCloud string
}

// Deadline gives the release-to-text bound of the LLM pass for rules, the
// rules-only text.
type Deadline func(rules string) time.Duration

// LLMCleanup runs the optional LLM pass of Cleanup on the rules-only text
// and returns the final text, the name of the Style it used and whether
// the text is the model's (false when it fell back to rules). Its context
// expires Options.CleanupDeadline(rules) after release; it must return the rules-only text
// when it cannot do better in time.
type LLMCleanup func(ctx context.Context, rules string) (text, style string, llm bool)

// CleanupDeadline bounds release to text when the LLM pass runs, for a
// Dictation of up to CleanupDeadlineWords words (about 6 s of speech).
const CleanupDeadline = 800 * time.Millisecond

// Longer Dictations get CleanupPerWord more per extra word, since the
// model must write out every word, up to MaxCleanupDeadline. The rate is
// set for a laptop GPU on battery, which generates at about half its
// speed on AC: a 33-word email took 830 ms there.
const (
	CleanupDeadlineWords = 15
	CleanupPerWord       = 40 * time.Millisecond
	MaxCleanupDeadline   = 4 * time.Second
)

// CleanupDeadlineFor is the release-to-text bound for the LLM pass of
// Cleanup on rules, the rules-only text.
func CleanupDeadlineFor(rules string) time.Duration {
	extra := len(strings.Fields(rules)) - CleanupDeadlineWords
	d := CleanupDeadline + time.Duration(max(extra, 0))*CleanupPerWord
	return min(d, MaxCleanupDeadline)
}

// A Cloud Cleanup model gets longer (ADR 0007): CloudCleanupDeadline up
// to CleanupDeadlineWords words, CloudCleanupPerWord per word over that,
// up to MaxCloudCleanupDeadline. The network round trip dominates.
const (
	CloudCleanupDeadline    = 3 * time.Second
	CloudCleanupPerWord     = 60 * time.Millisecond
	MaxCloudCleanupDeadline = 10 * time.Second
)

// CloudCleanupDeadlineFor is the release-to-text bound for Cloud Cleanup.
func CloudCleanupDeadlineFor(rules string) time.Duration {
	extra := len(strings.Fields(rules)) - CleanupDeadlineWords
	d := CloudCleanupDeadline + time.Duration(max(extra, 0))*CloudCleanupPerWord
	return min(d, MaxCloudCleanupDeadline)
}

// Timings break down where a Dictation's time went.
type Timings struct {
	// ReleaseToText runs from Stop to the text being ready, including
	// TrailingAudio, the final decode, Cleanup and, in the service, Insertion.
	ReleaseToText time.Duration
	// Insert is the time Insertion took, when the service inserted the text.
	Insert time.Duration
	// Cleanup is the time the Cleanup of the Transcript took.
	Cleanup time.Duration
	// FinalDecode is the time Finish took to decode the last chunk.
	FinalDecode time.Duration
	// ChunkDecodes is the time each Accept took while the user spoke.
	ChunkDecodes []time.Duration
}

// Result is a finished Dictation.
type Result struct {
	ID         uint64 // assigned by Service, counting from 1
	Transcript string
	// Language is the Transcript's language (ISO 639-1); empty means
	// unknown, which Cleanup treats as English.
	Language string
	// Text is the final text after Cleanup; it is what gets inserted.
	Text string
	// Style names the Style the LLM pass of Cleanup used; empty without it.
	Style   string
	Audio   time.Duration // length of audio recognized
	Model   string
	Timings Timings
	// InsertionMethod is how the text was inserted (commit, paste,
	// clipboard-only), or empty when it was not inserted.
	InsertionMethod string
	// SpeechCloud and CleanupCloud are "Provider · model" for a stage that
	// ran in the Cloud; empty means Local.
	SpeechCloud, CleanupCloud string
}

// Dictation is one spoken input in progress.
type Dictation struct {
	opts   Options
	model  string
	stream stt.Stream

	mu       sync.Mutex
	queue    [][]float32
	wake     chan struct{}
	closed   bool // no more audio accepted
	canceled bool

	done    chan struct{}
	samples int
	chunks  []time.Duration
}

// Begin starts a Dictation on engine. Feed it audio, then Stop or Cancel.
func Begin(engine stt.Engine, opts Options) *Dictation {
	d := &Dictation{
		opts:   opts,
		model:  engine.Name(),
		stream: engine.NewStream(),
		wake:   make(chan struct{}, 1),
		done:   make(chan struct{}),
	}
	go d.decodeLoop()
	return d
}

// Feed queues captured audio (16 kHz mono). It never blocks on decoding, so
// it is safe to call from an audio callback. Audio fed after the Dictation
// has closed is dropped.
func (d *Dictation) Feed(samples []float32) {
	buf := append([]float32(nil), samples...)
	d.mu.Lock()
	if d.closed {
		d.mu.Unlock()
		return
	}
	d.queue = append(d.queue, buf)
	d.mu.Unlock()
	select {
	case d.wake <- struct{}{}:
	default:
	}
}

func (d *Dictation) decodeLoop() {
	defer close(d.done)
	last := ""
	for {
		d.mu.Lock()
		q := d.queue
		d.queue = nil
		closed, canceled := d.closed, d.canceled
		d.mu.Unlock()

		if canceled {
			return
		}
		for _, buf := range q {
			t0 := time.Now()
			d.stream.Accept(buf)
			d.chunks = append(d.chunks, time.Since(t0))
			d.samples += len(buf)
			if p := d.stream.LiveText(); p != last {
				last = p
				if d.opts.OnLiveText != nil {
					d.opts.OnLiveText(p)
				}
			}
		}
		if closed && len(q) == 0 {
			return
		}
		if len(q) == 0 {
			<-d.wake
		}
	}
}

func (d *Dictation) close(cancel bool) {
	d.mu.Lock()
	d.closed = true
	d.canceled = d.canceled || cancel
	d.mu.Unlock()
	select {
	case d.wake <- struct{}{}:
	default:
	}
}

// Stop ends the Dictation: it keeps accepting audio for TrailingAudio, then
// decodes what remains and returns the Transcript.
func (d *Dictation) Stop() (Result, error) {
	release := time.Now()
	if d.opts.TrailingAudio > 0 {
		time.Sleep(d.opts.TrailingAudio)
	}
	d.close(false)
	<-d.done

	t0 := time.Now()
	text, err := d.stream.Finish()
	final := time.Since(t0)
	var lang string
	if lr, ok := d.stream.(stt.LanguageReporter); ok {
		lang = lr.Language()
	}
	d.stream.Close()
	if err != nil {
		return Result{}, err
	}

	t0 = time.Now()
	clean, style, llm := cleanup.RulesFor(text, lang), "", false
	if d.opts.LLMCleanup != nil && clean != "" {
		deadline := d.opts.CleanupDeadline
		if deadline == nil {
			deadline = CleanupDeadlineFor
		}
		ctx, cancel := context.WithDeadline(context.Background(), release.Add(deadline(clean)))
		clean, style, llm = d.opts.LLMCleanup(ctx, clean)
		cancel()
	}
	cleanTime := time.Since(t0)
	cleanupCloud := d.opts.CleanupCloud
	if !llm {
		cleanupCloud = "" // rules-only: the Cloud did not produce the text
	}

	return Result{
		Transcript:  text,
		Language:    lang,
		Text:        clean,
		Style:       style,
		Audio:       time.Duration(d.samples) * time.Second / stt.SampleRate,
		Model:       d.model,
		SpeechCloud: d.opts.SpeechCloud, CleanupCloud: cleanupCloud,
		Timings: Timings{
			ReleaseToText: time.Since(release),
			FinalDecode:   final,
			Cleanup:       cleanTime,
			ChunkDecodes:  d.chunks,
		},
	}, nil
}

// Cancel ends the Dictation and discards its audio and text.
func (d *Dictation) Cancel() {
	d.close(true)
	<-d.done
	d.stream.Close()
}
