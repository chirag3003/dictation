package dictation_test

import (
	"testing"
	"time"

	"github.com/chirag3003/dictation/internal/dictation"
)

const testTap = 60 * time.Millisecond

func newHotkeyService(t *testing.T, opts dictation.ServiceOptions) (*dictation.Service, *fakeMic, *recorder) {
	t.Helper()
	mic, rec := &fakeMic{}, newRecorder()
	opts.Events = rec.events()
	opts.TapThreshold = testTap
	svc := dictation.NewService(&fakeEngine{}, mic, opts)
	t.Cleanup(svc.Close)
	return svc, mic, rec
}

func TestTapStartsHandsFreeAndNextTapStops(t *testing.T) {
	svc, mic, rec := newHotkeyService(t, dictation.ServiceOptions{})

	svc.HotkeyDown()
	svc.HotkeyUp() // a tap: keeps listening
	if svc.State() != dictation.Listening {
		t.Fatalf("State after a tap = %v, want listening (Hands-free)", svc.State())
	}
	mic.speak(chunk())
	mic.speak(chunk())
	svc.HotkeyDown() // the second tap stops
	res := waitFinished(t, rec)
	svc.HotkeyUp()
	if res.Transcript != "word word" {
		t.Fatalf("Transcript = %q", res.Transcript)
	}
	if svc.State() != dictation.Idle {
		t.Fatalf("State = %v, want idle", svc.State())
	}
}

func TestHoldIsHoldToTalkAndStopsOnRelease(t *testing.T) {
	svc, mic, rec := newHotkeyService(t, dictation.ServiceOptions{})

	svc.HotkeyDown()
	mic.speak(chunk())
	time.Sleep(2 * testTap)
	svc.HotkeyUp()
	res := waitFinished(t, rec)
	if res.Transcript != "word" {
		t.Fatalf("Transcript = %q", res.Transcript)
	}
}

func TestCancelDuringHoldInsertsNothingAndReleaseIsIgnored(t *testing.T) {
	inserted := 0
	svc, mic, rec := newHotkeyService(t, dictation.ServiceOptions{
		Finish: func(dictation.Result) string { inserted++; return "commit" },
	})

	svc.HotkeyDown()
	mic.speak(chunk())
	time.Sleep(2 * testTap)
	svc.Cancel()
	if err := svc.HotkeyUp(); err != nil {
		t.Fatalf("HotkeyUp after Cancel: %v", err)
	}
	select {
	case res := <-rec.finished:
		t.Fatalf("got a finished Dictation %q after Cancel", res.Transcript)
	case <-time.After(100 * time.Millisecond):
	}
	if inserted != 0 || svc.State() != dictation.Idle {
		t.Fatalf("inserted %d times, state %v; want nothing inserted and idle", inserted, svc.State())
	}
}

func TestCancelEndsAHandsFreeDictation(t *testing.T) {
	svc, mic, rec := newHotkeyService(t, dictation.ServiceOptions{})

	svc.HotkeyDown()
	svc.HotkeyUp()
	mic.speak(chunk())
	svc.Cancel()
	if svc.State() != dictation.Idle {
		t.Fatalf("State = %v, want idle", svc.State())
	}
	// The next tap starts a fresh Dictation rather than stopping anything.
	svc.HotkeyDown()
	svc.HotkeyUp()
	if svc.State() != dictation.Listening {
		t.Fatalf("State after the next tap = %v, want listening", svc.State())
	}
	svc.HotkeyDown()
	svc.HotkeyUp()
	if res := waitFinished(t, rec); res.Transcript != "" {
		t.Fatalf("Transcript = %q, want the canceled audio gone", res.Transcript)
	}
}

func TestOverlappingDictationsAreInsertedInOrder(t *testing.T) {
	release := make(chan struct{})
	order := make(chan string, 2)
	calls := 0
	svc, mic, rec := newHotkeyService(t, dictation.ServiceOptions{
		Finish: func(r dictation.Result) string {
			calls++ // calls never overlap, or the race detector says so
			if calls == 1 {
				<-release // the first Insertion is slow
			}
			order <- r.Transcript
			return "commit"
		},
	})
	// Runs before the service's Close, which would otherwise wait forever
	// for the blocked Insertion when the test fails.
	t.Cleanup(func() {
		select {
		case <-release:
		default:
			close(release)
		}
	})

	hold := func(chunks int) {
		svc.HotkeyDown()
		for i := 0; i < chunks; i++ {
			mic.speak(chunk())
		}
		time.Sleep(2 * testTap)
		svc.HotkeyUp()
	}
	hold(1)
	time.Sleep(20 * time.Millisecond) // the first Dictation stops taking audio
	hold(2)                           // while the first is still being inserted
	select {
	case got := <-order:
		t.Fatalf("inserted %q while the first Dictation was still being inserted", got)
	case <-time.After(100 * time.Millisecond):
	}
	close(release)
	for _, want := range []string{"word", "word word"} {
		if got := <-order; got != want {
			t.Fatalf("inserted %q, want %q", got, want)
		}
		if res := waitFinished(t, rec); res.Transcript != want {
			t.Fatalf("finished %q, want %q", res.Transcript, want)
		}
	}
	if svc.State() != dictation.Idle {
		t.Fatalf("State = %v, want idle", svc.State())
	}
}

func TestPausedServiceIgnoresTheHotkeyUntilResumed(t *testing.T) {
	svc, _, _ := newHotkeyService(t, dictation.ServiceOptions{})

	svc.SetPaused(true)
	if svc.State() != dictation.Paused || !svc.Paused() {
		t.Fatalf("State = %v, want paused", svc.State())
	}
	if err := svc.HotkeyDown(); err != nil {
		t.Fatalf("HotkeyDown while paused: %v", err)
	}
	svc.HotkeyUp()
	if svc.State() != dictation.Paused {
		t.Fatalf("State after hotkey while paused = %v, want paused", svc.State())
	}
	if err := svc.Start(false); err == nil {
		t.Fatal("Start while paused succeeded")
	}

	svc.SetPaused(false)
	if svc.State() != dictation.Idle {
		t.Fatalf("State after resume = %v, want idle", svc.State())
	}
	svc.HotkeyDown()
	if svc.State() != dictation.Listening {
		t.Fatalf("State after hotkey = %v, want listening", svc.State())
	}
}

func TestPausingCancelsTheDictationInProgress(t *testing.T) {
	svc, mic, rec := newHotkeyService(t, dictation.ServiceOptions{})

	svc.HotkeyDown()
	svc.HotkeyUp()
	mic.speak(chunk())
	svc.SetPaused(true)
	select {
	case res := <-rec.finished:
		t.Fatalf("got a finished Dictation %q after pausing", res.Transcript)
	case <-time.After(100 * time.Millisecond):
	}
	if svc.State() != dictation.Paused {
		t.Fatalf("State = %v, want paused", svc.State())
	}
}
