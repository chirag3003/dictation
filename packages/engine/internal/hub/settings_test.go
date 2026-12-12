package hub

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/godbus/dbus/v5"

	"github.com/chirag3003/dictation/internal/config"
	"github.com/chirag3003/dictation/internal/dbusapi"
	"github.com/chirag3003/dictation/internal/models"
)

type fakeConfigService struct {
	reloads int
	used    []string
	err     error
	status  string
}

func (f *fakeConfigService) CleanupStatus() (string, error) { return f.status, f.err }

func (f *fakeConfigService) ReloadConfig() error { f.reloads++; return f.err }
func (f *fakeConfigService) UseModel(id string) error {
	f.used = append(f.used, id)
	return f.err
}

type fakeHotkey struct {
	accel string
	err   error
}

func (f *fakeHotkey) Get() (string, error) { return f.accel, f.err }
func (f *fakeHotkey) Set(a string) error   { f.accel = a; return f.err }

func newSettings(t *testing.T, svc ConfigService) (*Settings, string) {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "config.toml")
	s := NewSettings(path, svc, models.Store{Root: filepath.Join(dir, "models")}, &fakeHotkey{accel: "<Super>z"},
		func() ([]string, error) { return []string{"Built-in Mic", "USB Mic"}, nil })
	return s, path
}

func TestGetReturnsConfigHotkeyAndDevices(t *testing.T) {
	s, path := newSettings(t, &fakeConfigService{})
	if err := config.Set(path, "warm_mic_seconds", "5"); err != nil {
		t.Fatal(err)
	}
	v, err := s.Get()
	if err != nil {
		t.Fatal(err)
	}
	if v.WarmMicSeconds != 5 || !v.Sounds || v.RightCtrl || v.Hotkey != "<Super>z" || len(v.Devices) != 2 {
		t.Fatalf("got %+v", v)
	}
}

func TestGetSurvivesHotkeyAndDeviceErrors(t *testing.T) {
	s, _ := newSettings(t, &fakeConfigService{})
	s.hotkey = &fakeHotkey{err: errors.New("no schema")}
	s.devices = func() ([]string, error) { return nil, errors.New("no audio") }
	v, err := s.Get()
	if err != nil {
		t.Fatal(err)
	}
	if v.HotkeyError == "" || v.Devices == nil {
		t.Fatalf("got %+v", v)
	}
}

func TestSetWritesAndReloads(t *testing.T) {
	f := &fakeConfigService{}
	s, path := newSettings(t, f)
	r, err := s.Set("sounds", "false")
	if err != nil {
		t.Fatal(err)
	}
	c, _ := config.Load(path)
	if c.Sounds || f.reloads != 1 || !r.Applied || r.Note != "" {
		t.Fatalf("sounds %v reloads %d result %+v", c.Sounds, f.reloads, r)
	}
}

func TestSetDeviceNeedsRestart(t *testing.T) {
	s, _ := newSettings(t, &fakeConfigService{})
	r, err := s.Set("device", "USB Mic")
	if err != nil || !strings.Contains(r.Note, "restart") {
		t.Fatalf("got %+v, %v", r, err)
	}
}

func TestSetRefusesUnknownAndModelKeys(t *testing.T) {
	f := &fakeConfigService{}
	s, _ := newSettings(t, f)
	for _, k := range []string{"model", "num_threads", "bogus"} {
		if _, err := s.Set(k, "1"); err == nil {
			t.Errorf("%s: want error", k)
		}
	}
	if _, err := s.Set("history_days", "-1"); err == nil {
		t.Error("want error for a negative value")
	}
	if f.reloads != 0 {
		t.Fatalf("reloads %d", f.reloads)
	}
}

func TestSetWithServiceDownSaves(t *testing.T) {
	f := &fakeConfigService{err: dbus.Error{Name: "org.freedesktop.DBus.Error.ServiceUnknown"}}
	s, path := newSettings(t, f)
	r, err := s.Set("right_ctrl", "true")
	if err != nil || r.Applied {
		t.Fatalf("got %+v, %v", r, err)
	}
	if c, _ := config.Load(path); !c.RightCtrl {
		t.Fatal("not saved")
	}
	if r2, err := NewSettings(path, nil, s.store, nil, nil).Set("sounds", "true"); err != nil || r2.Applied {
		t.Fatalf("no bus: %+v, %v", r2, err)
	}
}

func TestSetWhileServiceLoadingSaves(t *testing.T) {
	s, path := newSettings(t, &fakeConfigService{err: dbusapi.ErrNotReady})
	r, err := s.Set("right_ctrl", "true")
	if err != nil || r.Applied {
		t.Fatalf("got %+v, %v", r, err)
	}
	if c, _ := config.Load(path); !c.RightCtrl {
		t.Fatal("not saved")
	}
}

func TestSetReloadErrorPropagates(t *testing.T) {
	s, _ := newSettings(t, &fakeConfigService{err: errors.New("bad history file")})
	if _, err := s.Set("history", "true"); err == nil {
		t.Fatal("want error")
	}
}

func TestSetHotkey(t *testing.T) {
	s, _ := newSettings(t, nil)
	if err := s.SetHotkey("  <Control><Alt>d "); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.hotkey.Get(); got != "<Control><Alt>d" {
		t.Fatalf("got %q", got)
	}
	if err := s.SetHotkey(" "); err == nil {
		t.Fatal("want error for an empty hotkey")
	}
}

// streaming and vadSegmented are a streaming and a VAD-segmented catalogue
// model.
func catalogueModels(t *testing.T) (streaming, vadSegmented models.Model) {
	t.Helper()
	for _, m := range models.SpeechModels() {
		if isStreaming(m) && streaming.ID == "" {
			streaming = m
		}
		if !isStreaming(m) && vadSegmented.ID == "" {
			vadSegmented = m
		}
	}
	if streaming.ID == "" || vadSegmented.ID == "" {
		t.Skip("catalogue lacks a streaming or VAD-segmented model")
	}
	return
}

func install(t *testing.T, store models.Store, m models.Model) {
	t.Helper()
	p := store.Path(m)
	if err := os.MkdirAll(p, 0o755); err != nil {
		t.Fatal(err)
	}
	if m.File != "" {
		if err := os.WriteFile(store.FilePath(m), nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func TestModelsListsCatalogueWithState(t *testing.T) {
	st, _ := catalogueModels(t)
	s, path := newSettings(t, nil)
	install(t, s.store, st)
	if err := config.SetModel(path, st.ID); err != nil {
		t.Fatal(err)
	}
	ms, err := s.Models()
	if err != nil {
		t.Fatal(err)
	}
	if len(ms) != len(models.SpeechModels()) {
		t.Fatalf("got %d models", len(ms))
	}
	for _, m := range ms {
		if m.ID == st.ID && (!m.Installed || !m.Selected || !m.Streaming) {
			t.Fatalf("got %+v", m)
		}
		if m.ID != st.ID && m.Selected {
			t.Fatalf("%s selected", m.ID)
		}
	}
}

func TestDownloadReportsProgressAndPullsVAD(t *testing.T) {
	_, seg := catalogueModels(t)
	s, _ := newSettings(t, nil)
	release := make(chan struct{})
	var pulled []string
	s.pull = func(ctx context.Context, m models.Model, p models.Progress) error {
		pulled = append(pulled, m.ID)
		if m.ID == seg.ID {
			p(50, 100)
			<-release
		}
		install(t, s.store, m)
		return nil
	}
	if err := s.Download(seg.ID); err != nil {
		t.Fatal(err)
	}
	if err := s.Download(seg.ID); err == nil {
		t.Fatal("want error for a second download of the same model")
	}
	waitFor(t, func() bool { m := find(t, s, seg.ID); return m.Downloading && m.Done == 50 && m.Total == 100 })
	close(release)
	waitFor(t, func() bool { m := find(t, s, seg.ID); return !m.Downloading && m.Installed })
	if len(pulled) != 2 || pulled[1] != models.SileroVAD.ID {
		t.Fatalf("pulled %v", pulled)
	}
}

func TestDownloadErrorIsShown(t *testing.T) {
	st, _ := catalogueModels(t)
	s, _ := newSettings(t, nil)
	s.pull = func(context.Context, models.Model, models.Progress) error { return errors.New("checksum mismatch") }
	if err := s.Download(st.ID); err != nil {
		t.Fatal(err)
	}
	waitFor(t, func() bool { m := find(t, s, st.ID); return !m.Downloading && m.Error == "checksum mismatch" })
}

func TestDeleteRefusesSelectedModel(t *testing.T) {
	st, seg := catalogueModels(t)
	s, path := newSettings(t, nil)
	install(t, s.store, st)
	install(t, s.store, seg)
	_ = config.SetModel(path, st.ID)
	if err := s.Delete(st.ID); err == nil {
		t.Fatal("want error deleting the selected model")
	}
	if err := s.Delete(seg.ID); err != nil || s.store.Installed(seg) {
		t.Fatalf("delete: %v", err)
	}
}

func TestUseModel(t *testing.T) {
	st, seg := catalogueModels(t)
	f := &fakeConfigService{}
	s, path := newSettings(t, f)
	if err := s.Use(st.ID); err == nil {
		t.Fatal("want error for a model that is not installed")
	}
	install(t, s.store, st)
	if err := s.Use(st.ID); err != nil || len(f.used) != 1 {
		t.Fatalf("use: %v, used %v", err, f.used)
	}
	// Service down: the choice is saved for the next start.
	install(t, s.store, seg)
	install(t, s.store, models.SileroVAD)
	f.err = dbus.Error{Name: "org.freedesktop.DBus.Error.ServiceUnknown"}
	if err := s.Use(seg.ID); err != nil {
		t.Fatal(err)
	}
	if c, _ := config.Load(path); c.Model != seg.ID {
		t.Fatalf("model %q", c.Model)
	}
	f.err = dbusapi.ErrBusy
	if err := s.Use(st.ID); !errors.Is(err, dbusapi.ErrBusy) {
		t.Fatalf("got %v", err)
	}
}

func find(t *testing.T, s *Settings, id string) Model {
	t.Helper()
	ms, err := s.Models()
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range ms {
		if m.ID == id {
			return m
		}
	}
	t.Fatalf("no model %s", id)
	return Model{}
}

func waitFor(t *testing.T, ok func() bool) {
	t.Helper()
	for deadline := time.Now().Add(2 * time.Second); time.Now().Before(deadline); time.Sleep(5 * time.Millisecond) {
		if ok() {
			return
		}
	}
	t.Fatal("timed out")
}

func TestSummaryReadsNoDevicesAndAsksNoService(t *testing.T) {
	s, path := newSettings(t, nil)
	s.devices = func() ([]string, error) { t.Fatal("Summary listed microphones"); return nil, nil }
	if err := config.Set(path, "cleanup_llm", "true"); err != nil {
		t.Fatal(err)
	}
	sum, err := s.Summary()
	if err != nil {
		t.Fatal(err)
	}
	if sum != (Summary{Hotkey: "<Super>z", CleanupLLM: true}) {
		t.Fatalf("got %+v", sum)
	}
	s.hotkey = &fakeHotkey{err: errors.New("no schema")}
	if sum, err := s.Summary(); err != nil || sum.Hotkey != "" {
		t.Fatalf("hotkey error: got %+v, %v", sum, err)
	}
}
