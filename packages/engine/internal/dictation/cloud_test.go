package dictation_test

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/chirag3003/dictation/internal/dictation"
	"github.com/chirag3003/dictation/internal/models"
	"github.com/chirag3003/dictation/internal/stt"
)

type codedErr struct{ code string }

func (e codedErr) Error() string     { return "coded " + e.code }
func (e codedErr) ErrorCode() string { return e.code }

// cloudEngine is a fakeEngine like a Cloud one: it can refuse to start,
// and its streams fail with a coded error.
type cloudEngine struct {
	fakeEngine
	startErr  error
	finishErr error
	closed    bool
}

func (e *cloudEngine) Close() { e.closed = true }

func (e *cloudEngine) CheckStart() error { return e.startErr }
func (e *cloudEngine) Where() string     { return "P · m" }
func (e *cloudEngine) NewStream() stt.Stream {
	return &errStream{err: e.finishErr}
}

type errStream struct {
	fakeStream
	err error
}

func (s *errStream) Finish() (stt.Transcript, error) {
	if s.err != nil {
		return "", s.err
	}
	return s.fakeStream.Finish()
}

func TestCodedRecognitionErrorKeepsItsCode(t *testing.T) {
	mic, rec := &fakeMic{}, newRecorder()
	svc := dictation.NewService(&cloudEngine{finishErr: codedErr{"rate-limited"}}, mic, dictation.ServiceOptions{Events: rec.events()})
	svc.Start(true)
	mic.speak(chunk())
	svc.Stop()
	svc.Close()
	if len(rec.errors) != 1 || rec.errors[0] != "rate-limited" {
		t.Fatalf("errors = %v", rec.errors)
	}
	if len(rec.finished) != 0 {
		t.Fatal("reported as finished")
	}
}

func TestStartRefusedByTheEngine(t *testing.T) {
	mic, rec := &fakeMic{}, newRecorder()
	refuse := codedErr{"offline"}
	svc := dictation.NewService(&cloudEngine{startErr: refuse}, mic, dictation.ServiceOptions{Events: rec.events()})
	defer svc.Close()
	if err := svc.Start(true); !errors.Is(err, refuse) {
		t.Fatalf("Start = %v", err)
	}
	if svc.State() != dictation.Idle || mic.isOpen() {
		t.Fatalf("state %s, mic open %v", svc.State(), mic.isOpen())
	}
	if len(rec.errors) != 1 || rec.errors[0] != "offline" {
		t.Fatalf("errors = %v", rec.errors)
	}
}

func TestSwitchingToCloudFreesLocalAndBackReloadsIt(t *testing.T) {
	m := moonshine(t)
	sw, svc, first, persisted := newSwitcher(t, m, models.SileroVAD)
	c := &cloudEngine{fakeEngine: fakeEngine{name: "cloud:p:m"}}
	if err := sw.UseCloud(c); err != nil {
		t.Fatal(err)
	}
	if svc.Engine() != c || !first.closed {
		t.Fatalf("engine %v, Local freed %v", svc.Engine(), first.closed)
	}
	// Picking a Local model while Cloud only saves the choice.
	if err := sw.Use(m.ID); err != nil || svc.Engine() != c || len(*persisted) != 1 {
		t.Fatalf("Use while Cloud: %v, engine %v, persisted %v", err, svc.Engine(), *persisted)
	}
	if err := sw.UseLocal(m.ID); err != nil {
		t.Fatal(err)
	}
	if svc.Model() != m.ID {
		t.Fatalf("Model = %s", svc.Model())
	}
	if err := sw.UseLocal(m.ID); err != nil { // already Local: nothing to do
		t.Fatal(err)
	}
}

func TestSwitchingBackToAMissingLocalModelStopsCloudAndRefusesDictations(t *testing.T) {
	m := moonshine(t)
	sw, svc, _, _ := newSwitcher(t)
	c := &cloudEngine{fakeEngine: fakeEngine{name: "cloud:p:m"}}
	sw.UseCloud(c)
	err := sw.UseLocal(m.ID)
	if !errors.Is(err, dictation.ErrNeedsDownload) || !strings.Contains(err.Error(), "download it") {
		t.Fatalf("err = %v", err)
	}
	if svc.Engine() == stt.Engine(c) || !c.closed {
		t.Fatal("Cloud engine kept while config says Local")
	}
	if _, ok := svc.Engine().(stt.Remote); ok {
		t.Fatal("speech still in the Cloud")
	}
	if err := svc.Start(true); err == nil || !strings.Contains(err.Error(), "not downloaded") {
		t.Fatalf("Start = %v", err)
	}
	// Once downloaded, applying Local again loads it.
	for _, x := range []models.Model{m, models.SileroVAD} {
		os.MkdirAll(sw.Store.Path(x), 0o755)
		if x.File != "" {
			os.WriteFile(sw.Store.FilePath(x), nil, 0o644)
		}
	}
	if err := sw.UseLocal(m.ID); err != nil {
		t.Fatal(err)
	}
	if svc.Model() != m.ID {
		t.Fatalf("Model = %s", svc.Model())
	}
	if err := svc.Start(true); err != nil {
		t.Fatal(err)
	}
}

func TestResultAndStartedSignalNameTheCloudStages(t *testing.T) {
	mic, rec := &fakeMic{}, newRecorder()
	var speech, cleanup []string
	ev := rec.events()
	ev.CloudChosen = func(s, c string) { speech, cleanup = append(speech, s), append(cleanup, c) }
	svc := dictation.NewService(&cloudEngine{}, mic, dictation.ServiceOptions{
		Events:       ev,
		CleanupCloud: func() string { return "Q · big" },
		PrepareCleanup: func() (dictation.LLMCleanup, dictation.Deadline) {
			return func(_ context.Context, rules string) (string, string, bool) { return rules + "!", "Chat", true }, nil
		},
	})
	defer svc.Close()
	svc.Start(true)
	if len(speech) != 1 || speech[0] != "P · m" || cleanup[0] != "Q · big" {
		t.Fatalf("CloudChosen = %v %v", speech, cleanup)
	}
	mic.speak(chunk())
	svc.Stop()
	res := waitFinished(t, rec)
	if res.SpeechCloud != "P · m" || res.CleanupCloud != "Q · big" {
		t.Fatalf("Result = %+v", res)
	}
}

func TestLocalDictationHasNoCloudStages(t *testing.T) {
	mic, rec := &fakeMic{}, newRecorder()
	var got []string
	ev := rec.events()
	ev.CloudChosen = func(s, c string) { got = append(got, s+"|"+c) }
	svc := dictation.NewService(&fakeEngine{}, mic, dictation.ServiceOptions{Events: ev})
	defer svc.Close()
	svc.Start(true)
	mic.speak(chunk())
	svc.Stop()
	res := waitFinished(t, rec)
	if res.SpeechCloud != "" || res.CleanupCloud != "" || len(got) != 1 || got[0] != "|" {
		t.Fatalf("Result = %+v, signals %v", res, got)
	}
}

func waitEngine(t *testing.T, svc *dictation.Service, want stt.Engine) {
	t.Helper()
	for i := 0; i < 200 && svc.Engine() != want; i++ {
		time.Sleep(10 * time.Millisecond)
	}
	if svc.Engine() != want {
		t.Fatalf("engine %v, want %v", svc.Engine(), want)
	}
}

func TestSwitchToCloudDuringADictationAppliesWhenItEnds(t *testing.T) {
	sw, svc, first, _ := newSwitcher(t)
	if err := svc.Start(false); err != nil {
		t.Fatal(err)
	}
	stale := &cloudEngine{fakeEngine: fakeEngine{name: "cloud:p:old"}}
	c := &cloudEngine{fakeEngine: fakeEngine{name: "cloud:p:m"}}
	if err := sw.UseCloud(stale); !errors.Is(err, dictation.ErrSwitchPending) {
		t.Fatalf("UseCloud while listening = %v", err)
	}
	if err := sw.UseCloud(c); !errors.Is(err, dictation.ErrSwitchPending) { // the latest wins
		t.Fatalf("UseCloud while listening = %v", err)
	}
	if svc.Engine() != stt.Engine(first) {
		t.Fatal("switched during the Dictation")
	}
	if !stale.closed {
		t.Fatal("replaced pending engine not freed")
	}
	svc.Stop()
	waitEngine(t, svc, c)
}

func TestSwitchToLocalDuringADictationAppliesWhenItEnds(t *testing.T) {
	m := moonshine(t)
	sw, svc, _, _ := newSwitcher(t, m, models.SileroVAD)
	c := &cloudEngine{fakeEngine: fakeEngine{name: "cloud:p:m"}}
	sw.UseCloud(c)
	svc.Start(false)
	if err := sw.UseLocal(m.ID); !errors.Is(err, dictation.ErrSwitchPending) {
		t.Fatalf("UseLocal while listening = %v", err)
	}
	svc.Stop()
	for i := 0; i < 200 && svc.Model() != m.ID; i++ {
		time.Sleep(10 * time.Millisecond)
	}
	if svc.Model() != m.ID {
		t.Fatalf("Model = %s", svc.Model())
	}
}

func TestUseLocalCancelsAPendingCloudSwitch(t *testing.T) {
	sw, svc, first, _ := newSwitcher(t)
	svc.Start(false)
	c := &cloudEngine{fakeEngine: fakeEngine{name: "cloud:p:m"}}
	sw.UseCloud(c)
	if err := sw.UseLocal(models.NemotronEN.ID); err != nil {
		t.Fatal(err)
	}
	svc.Stop()
	time.Sleep(50 * time.Millisecond)
	if svc.Engine() != stt.Engine(first) || !c.closed {
		t.Fatalf("engine %v, pending Cloud freed %v", svc.Engine(), c.closed)
	}
}

func TestCloudCleanupThatFellBackIsNotRecorded(t *testing.T) {
	mic, rec := &fakeMic{}, newRecorder()
	svc := dictation.NewService(&fakeEngine{}, mic, dictation.ServiceOptions{
		Events:       rec.events(),
		CleanupCloud: func() string { return "Q · big" },
		PrepareCleanup: func() (dictation.LLMCleanup, dictation.Deadline) {
			return func(_ context.Context, rules string) (string, string, bool) { return rules, "Chat", false }, nil
		},
	})
	defer svc.Close()
	svc.Start(true)
	mic.speak(chunk())
	svc.Stop()
	if res := waitFinished(t, rec); res.CleanupCloud != "" {
		t.Fatalf("CleanupCloud = %q after a rules-only fallback", res.CleanupCloud)
	}
}
