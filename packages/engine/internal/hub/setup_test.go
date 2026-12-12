package hub

import (
	"errors"
	"github.com/chirag3003/dictation/internal/config"
	"github.com/chirag3003/dictation/internal/provider"
	"path/filepath"
	"sync"
	"testing"
)

type fakeExtensions struct {
	known, enabled bool
	err, enableErr error
	enables        int
}

func (f *fakeExtensions) Info(string) (ExtInfo, error) {
	return ExtInfo{Known: f.known, Enabled: f.enabled}, f.err
}
func (f *fakeExtensions) Enable(string) error {
	f.enables++
	if f.enableErr == nil {
		f.enabled = true
	}
	return f.enableErr
}

func newSetup(t *testing.T, ext Extensions, installed bool) *Setup {
	t.Helper()
	return NewSetup(filepath.Join(t.TempDir(), "setup-done"), ext, "x@y", func() bool { return installed }, nil)
}

func TestSetupNotDoneUntilMarked(t *testing.T) {
	s := newSetup(t, &fakeExtensions{}, true)
	if st := s.Status(); st.Done {
		t.Fatal("done before marking")
	}
	if err := s.MarkDone(); err != nil {
		t.Fatal(err)
	}
	if st := s.Status(); !st.Done {
		t.Fatal("not done after marking")
	}
}

func TestExtensionStates(t *testing.T) {
	cases := []struct {
		name      string
		ext       Extensions
		installed bool
		want      string
	}{
		{"enabled", &fakeExtensions{known: true, enabled: true}, true, ExtEnabled},
		{"disabled", &fakeExtensions{known: true}, true, ExtDisabled},
		{"needs logout", &fakeExtensions{}, true, ExtNeedsLogout},
		{"missing", &fakeExtensions{}, false, ExtMissing},
		{"no shell", nil, true, ExtUnknown},
		{"shell error", &fakeExtensions{err: errors.New("boom")}, true, ExtUnknown},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := newSetup(t, c.ext, c.installed).Status().Extension
			if got.State != c.want || got.Message == "" && c.want != ExtEnabled {
				t.Fatalf("got %+v, want %s", got, c.want)
			}
		})
	}
}

func TestEnableExtension(t *testing.T) {
	f := &fakeExtensions{known: true}
	s := newSetup(t, f, true)
	st, err := s.EnableExtension()
	if err != nil || f.enables != 1 || st.State != ExtEnabled {
		t.Fatalf("got %+v %v", st, err)
	}
}

func TestEnableExtensionNeedsLogoutDoesNotCallShell(t *testing.T) {
	f := &fakeExtensions{}
	st, err := newSetup(t, f, true).EnableExtension()
	if err != nil || f.enables != 0 || st.State != ExtNeedsLogout {
		t.Fatalf("got %+v %v", st, err)
	}
}

func TestEnableExtensionError(t *testing.T) {
	f := &fakeExtensions{known: true, enableErr: errors.New("nope")}
	if _, err := newSetup(t, f, true).EnableExtension(); err == nil {
		t.Fatal("want error")
	}
}

type fakeMic struct {
	mu     sync.Mutex
	open   bool
	device string
	feed   func([]float32)
}

func (f *fakeMic) Open(cb func([]float32)) error {
	f.mu.Lock()
	f.open, f.feed = true, cb
	f.mu.Unlock()
	return nil
}
func (f *fakeMic) Close() { f.mu.Lock(); f.open = false; f.mu.Unlock() }

func TestMicTestReportsLevel(t *testing.T) {
	m := &fakeMic{}
	s := NewSetup(filepath.Join(t.TempDir(), "d"), nil, "x", func() bool { return false },
		func(device string) MicSource { m.device = device; return m })
	if err := s.StartMicTest("USB Mic"); err != nil {
		t.Fatal(err)
	}
	if !m.open || m.device != "USB Mic" {
		t.Fatalf("mic %+v", m)
	}
	m.feed([]float32{0.5, -0.5, 0.5, -0.5})
	if l := s.MicLevel(); l < 0.49 || l > 0.51 {
		t.Fatalf("level %v", l)
	}
	s.StopMicTest()
	if m.open {
		t.Fatal("still open")
	}
	if l := s.MicLevel(); l != 0 {
		t.Fatalf("level after stop %v", l)
	}
}

func TestMicTestUnavailable(t *testing.T) {
	if err := newSetup(t, nil, true).StartMicTest(""); err == nil {
		t.Fatal("want error")
	}
}

func cloudStage(f *fakeStageService, st provider.Stage, consent bool) {
	f.stages[st] = config.Stage{Mode: config.Cloud, Provider: "openai-1", Model: "m"}
	f.consented["openai-1/"+string(st)] = consent
}

func TestSetupPlanDefaultNeedsSpeechDownload(t *testing.T) {
	plan, err := NewStages(newFakeStages()).SetupPlan()
	if err != nil {
		t.Fatal(err)
	}
	if !plan.SpeechDownload || plan.SpeechCloud || plan.CleanupCloud {
		t.Fatalf("default plan = %+v", plan)
	}
}

func TestSetupPlanSpeechCloudNeedsNoDownload(t *testing.T) {
	f := newFakeStages()
	cloudStage(f, provider.Speech, true)
	plan, _ := NewStages(f).SetupPlan()
	if plan.SpeechDownload || !plan.SpeechCloud {
		t.Fatalf("plan = %+v", plan)
	}
}

func TestSetupPlanCloudWithoutConsentStillDownloads(t *testing.T) {
	f := newFakeStages()
	cloudStage(f, provider.Speech, false)
	plan, _ := NewStages(f).SetupPlan()
	if !plan.SpeechDownload || plan.SpeechCloud {
		t.Fatalf("plan = %+v", plan)
	}
}

func TestSetupPlanOneStageCloudKeepsOtherDownload(t *testing.T) {
	f := newFakeStages()
	cloudStage(f, provider.Cleanup, true)
	plan, _ := NewStages(f).SetupPlan()
	if !plan.SpeechDownload || !plan.CleanupCloud {
		t.Fatalf("plan = %+v", plan)
	}
}

func TestSetupPlanNoServiceFallsBackToDownload(t *testing.T) {
	plan, err := NewStages(nil).SetupPlan()
	if err == nil || !plan.SpeechDownload {
		t.Fatalf("plan = %+v, err = %v", plan, err)
	}
}
