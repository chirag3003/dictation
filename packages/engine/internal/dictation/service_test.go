package dictation_test

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/chirag3003/dictation/internal/dictation"
)

func waitFinished(t *testing.T, r *recorder) dictation.Result {
	t.Helper()
	select {
	case res := <-r.finished:
		return res
	case <-time.After(2 * time.Second):
		t.Fatal("no finished Dictation")
		return dictation.Result{}
	}
}

func TestServiceRunsADictationFromStartToFinished(t *testing.T) {
	mic, rec := &fakeMic{}, newRecorder()
	svc := dictation.NewService(&fakeEngine{}, mic, dictation.ServiceOptions{Events: rec.events()})
	defer svc.Close()

	if err := svc.Start(true); err != nil {
		t.Fatalf("Start: %v", err)
	}
	if svc.State() != dictation.Listening {
		t.Fatalf("State = %v, want listening", svc.State())
	}
	mic.speak(chunk())
	mic.speak(chunk())
	if err := svc.Stop(); err != nil {
		t.Fatalf("Stop: %v", err)
	}
	res := waitFinished(t, rec)

	if res.Transcript != "word word" {
		t.Fatalf("Transcript = %q", res.Transcript)
	}
	if svc.State() != dictation.Idle {
		t.Fatalf("State after finish = %v, want idle", svc.State())
	}
	want := []dictation.State{dictation.Listening, dictation.Finishing, dictation.Idle}
	if got := rec.stateLog(); !slices.Equal(got, want) {
		t.Fatalf("states = %v, want %v", got, want)
	}
}

func TestMicStaysWarmBetweenDictationsThenCloses(t *testing.T) {
	mic, rec := &fakeMic{}, newRecorder()
	svc := dictation.NewService(&fakeEngine{}, mic, dictation.ServiceOptions{
		Events:  rec.events(),
		WarmMic: 150 * time.Millisecond,
	})
	defer svc.Close()

	svc.Start(true)
	svc.Stop()
	waitFinished(t, rec)
	if !mic.isOpen() {
		t.Fatal("mic closed right after the Dictation, want it warm")
	}
	svc.Start(true) // within the warm window: reuses the open mic
	svc.Stop()
	waitFinished(t, rec)
	if n := mic.openCount(); n != 1 {
		t.Fatalf("mic opened %d times, want 1", n)
	}
	time.Sleep(300 * time.Millisecond)
	if mic.isOpen() {
		t.Fatal("mic still open after the warm window")
	}
}

func TestCancelDiscardsTheDictation(t *testing.T) {
	mic, rec := &fakeMic{}, newRecorder()
	svc := dictation.NewService(&fakeEngine{}, mic, dictation.ServiceOptions{Events: rec.events()})
	defer svc.Close()

	svc.Start(true)
	mic.speak(chunk())
	svc.Cancel()

	if svc.State() != dictation.Idle {
		t.Fatalf("State = %v, want idle", svc.State())
	}
	select {
	case res := <-rec.finished:
		t.Fatalf("got a finished Dictation %q after Cancel", res.Transcript)
	case <-time.After(100 * time.Millisecond):
	}
	if err := svc.Stop(); err != dictation.ErrNotListening {
		t.Fatalf("Stop after Cancel = %v, want ErrNotListening", err)
	}
}

func TestStartReportsMicFailure(t *testing.T) {
	mic, rec := &fakeMic{failErr: errors.New("no device")}, newRecorder()
	svc := dictation.NewService(&fakeEngine{}, mic, dictation.ServiceOptions{Events: rec.events()})
	defer svc.Close()

	if err := svc.Start(true); err == nil {
		t.Fatal("Start succeeded without a mic")
	}
	if svc.State() != dictation.Idle {
		t.Fatalf("State = %v, want idle", svc.State())
	}
	rec.mu.Lock()
	defer rec.mu.Unlock()
	if !slices.Equal(rec.errors, []string{dictation.ErrMic}) {
		t.Fatalf("errors = %v, want [%s]", rec.errors, dictation.ErrMic)
	}
}

func TestLevelIsRateLimited(t *testing.T) {
	mic, rec := &fakeMic{}, newRecorder()
	svc := dictation.NewService(&fakeEngine{}, mic, dictation.ServiceOptions{Events: rec.events()})
	defer svc.Close()

	svc.Start(true)
	// 100 audio buffers over ~200 ms: at ~30 Hz that is about 6 levels.
	for i := 0; i < 100; i++ {
		mic.speak(make([]float32, 32))
		time.Sleep(2 * time.Millisecond)
	}
	svc.Cancel()
	rec.mu.Lock()
	defer rec.mu.Unlock()
	if rec.levels < 3 || rec.levels > 12 {
		t.Fatalf("got %d level events over ~200 ms, want about 6", rec.levels)
	}
}

func TestStatsRecordRecentLatencies(t *testing.T) {
	mic, rec := &fakeMic{}, newRecorder()
	svc := dictation.NewService(&fakeEngine{}, mic, dictation.ServiceOptions{Events: rec.events()})
	defer svc.Close()

	for i := 0; i < 3; i++ {
		svc.Start(true)
		svc.Stop()
		res := waitFinished(t, rec)
		if res.ID != uint64(i+1) {
			t.Fatalf("Dictation %d has ID %d", i+1, res.ID)
		}
	}
	if n := len(svc.RecentLatencies()); n != 3 {
		t.Fatalf("RecentLatencies has %d entries, want 3", n)
	}
	if svc.Model() != "fake" {
		t.Fatalf("Model = %q", svc.Model())
	}
}

func TestFinishedDictationIsInsertedBeforeBeingReported(t *testing.T) {
	mic, rec := &fakeMic{}, newRecorder()
	inserted := make(chan string, 1)
	var svc *dictation.Service
	svc = dictation.NewService(&fakeEngine{}, mic, dictation.ServiceOptions{
		Events: rec.events(),
		Finish: func(r dictation.Result) string {
			inserted <- r.Text
			time.Sleep(20 * time.Millisecond)
			return "commit"
		},
	})
	defer svc.Close()

	svc.Start(true)
	mic.speak(chunk())
	svc.Stop()
	res := waitFinished(t, rec)

	if got := <-inserted; got != "Word." {
		t.Fatalf("inserted %q, want the rules Cleanup text %q", got, "Word.")
	}
	if res.Transcript != "word" || res.Text != "Word." {
		t.Fatalf("Transcript, Text = %q, %q; want %q, %q", res.Transcript, res.Text, "word", "Word.")
	}
	if res.InsertionMethod != "commit" {
		t.Fatalf("InsertionMethod = %q", res.InsertionMethod)
	}
	if res.Timings.Insert < 20*time.Millisecond || res.Timings.ReleaseToText < res.Timings.Insert {
		t.Fatalf("Timings = %+v, want Insert ≥ 20ms and included in ReleaseToText", res.Timings)
	}
	want := []dictation.State{dictation.Listening, dictation.Finishing, dictation.Inserting, dictation.Idle}
	if got := rec.stateLog(); !slices.Equal(got, want) {
		t.Fatalf("states = %v, want %v", got, want)
	}
}

func TestEmptyTranscriptIsNotInserted(t *testing.T) {
	mic, rec := &fakeMic{}, newRecorder()
	called := false
	svc := dictation.NewService(&fakeEngine{}, mic, dictation.ServiceOptions{
		Events: rec.events(),
		Finish: func(dictation.Result) string { called = true; return "commit" },
	})
	defer svc.Close()

	svc.Start(true)
	svc.Stop() // no speech
	res := waitFinished(t, rec)
	if called || res.InsertionMethod != "" {
		t.Fatalf("empty Transcript was inserted (method %q)", res.InsertionMethod)
	}
}

func TestDictationStartedWithoutInsertionIsOnlyReported(t *testing.T) {
	mic, rec := &fakeMic{}, newRecorder()
	called := false
	svc := dictation.NewService(&fakeEngine{}, mic, dictation.ServiceOptions{
		Events: rec.events(),
		Finish: func(dictation.Result) string { called = true; return "commit" },
	})
	defer svc.Close()

	svc.Start(false)
	mic.speak(chunk())
	svc.Stop()
	res := waitFinished(t, rec)
	if called || res.InsertionMethod != "" || res.Transcript != "word" {
		t.Fatalf("got %+v, inserted=%v; want Transcript reported but not inserted", res, called)
	}
}

func TestCloseWaitsForAFinishingDictation(t *testing.T) {
	mic, rec := &fakeMic{}, newRecorder()
	svc := dictation.NewService(&fakeEngine{}, mic, dictation.ServiceOptions{
		Events:        rec.events(),
		TrailingAudio: 50 * time.Millisecond,
	})
	svc.Start(true)
	mic.speak(chunk())
	svc.Stop()
	svc.Close() // the engine is freed after this returns, so nothing may still use it

	select {
	case <-rec.finished:
	default:
		t.Fatal("Close returned before the finishing Dictation completed")
	}
}

func TestSetEngineSwitchesModelForTheNextDictation(t *testing.T) {
	mic, rec := &fakeMic{}, newRecorder()
	first := &fakeEngine{name: "first"}
	svc := dictation.NewService(first, mic, dictation.ServiceOptions{Events: rec.events()})
	defer svc.Close()

	old, err := svc.SetEngine(&fakeEngine{name: "second"})
	if err != nil {
		t.Fatalf("SetEngine: %v", err)
	}
	if old != first {
		t.Fatalf("SetEngine returned %v, want the first engine", old)
	}
	if svc.Model() != "second" {
		t.Fatalf("Model = %q, want second", svc.Model())
	}
	if err := svc.Start(false); err != nil {
		t.Fatal(err)
	}
	mic.speak(chunk())
	if err := svc.Stop(); err != nil {
		t.Fatal(err)
	}
	if res := waitFinished(t, rec); res.Model != "second" {
		t.Fatalf("Result.Model = %q, want second", res.Model)
	}
}

func TestSetEngineRefusedWhileADictationIsInProgress(t *testing.T) {
	mic, rec := &fakeMic{}, newRecorder()
	svc := dictation.NewService(&fakeEngine{}, mic, dictation.ServiceOptions{Events: rec.events()})
	defer svc.Close()

	if err := svc.Start(false); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.SetEngine(&fakeEngine{name: "second"}); !errors.Is(err, dictation.ErrBusy) {
		t.Fatalf("SetEngine while listening: err = %v, want ErrBusy", err)
	}
	if svc.Model() != "fake" {
		t.Fatalf("Model = %q, want fake", svc.Model())
	}
}

func TestCleanupIsPreparedWhenTheDictationStartsAndItsStyleRecorded(t *testing.T) {
	mic, rec := &fakeMic{}, newRecorder()
	prepared := 0
	svc := dictation.NewService(&fakeEngine{}, mic, dictation.ServiceOptions{
		Events: rec.events(),
		PrepareCleanup: func() (dictation.LLMCleanup, dictation.Deadline) {
			prepared++
			return func(_ context.Context, rules string) (string, string, bool) { return rules + " (chat)", "Chat", true }, nil
		},
	})
	defer svc.Close()
	if err := svc.Start(true); err != nil {
		t.Fatal(err)
	}
	if prepared != 1 {
		t.Fatalf("prepared %d times at Start, want 1", prepared)
	}
	mic.speak(chunk())
	svc.Stop()
	res := waitFinished(t, rec)
	if res.Style != "Chat" || res.Text != "Word. (chat)" {
		t.Fatalf("Result = %+v", res)
	}
}

func TestFailedRecognitionReportsAnErrorAndInsertsNothing(t *testing.T) {
	mic, rec := &fakeMic{}, newRecorder()
	inserted := 0
	svc := dictation.NewService(&failingEngine{}, mic, dictation.ServiceOptions{
		Events: rec.events(),
		Finish: func(dictation.Result) string { inserted++; return "commit" },
	})
	defer svc.Close()

	svc.Start(true)
	mic.speak(chunk())
	svc.Stop()
	svc.Close() // waits for the finishing Dictation

	if inserted != 0 {
		t.Fatal("a failed recognition was inserted")
	}
	select {
	case res := <-rec.finished:
		t.Fatalf("a failed recognition was reported as finished (history): %+v", res)
	default:
	}
	rec.mu.Lock()
	errs := append([]string(nil), rec.errors...)
	rec.mu.Unlock()
	if len(errs) != 1 || errs[0] != dictation.ErrRecognition {
		t.Fatalf("error events = %v, want [%s]", errs, dictation.ErrRecognition)
	}
	if got := svc.State(); got != dictation.Idle {
		t.Fatalf("state = %s, want idle", got)
	}
}

func TestDictationWorksAfterAFailedRecognition(t *testing.T) {
	mic, rec := &fakeMic{}, newRecorder()
	svc := dictation.NewService(&failingEngine{}, mic, dictation.ServiceOptions{Events: rec.events()})
	defer svc.Close()

	svc.Start(true)
	mic.speak(chunk())
	svc.Stop()
	deadline := time.After(2 * time.Second)
	for svc.State() != dictation.Idle || len(rec.stateLog()) < 3 {
		select {
		case <-deadline:
			t.Fatal("service did not return to idle")
		case <-time.After(5 * time.Millisecond):
		}
	}
	svc.SetEngine(&fakeEngine{})
	svc.Start(true)
	mic.speak(chunk())
	svc.Stop()
	if res := waitFinished(t, rec); res.Transcript != "word" {
		t.Fatalf("next Dictation = %q, want word", res.Transcript)
	}
}
