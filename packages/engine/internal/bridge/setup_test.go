package bridge

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/chirag3003/dictation/internal/hub"
)

// call dispatches one method through the registry, as a request would.
func call(t *testing.T, h Hub, name string, params string) (any, error) {
	t.Helper()
	m, ok := testServer(h).Registry().Lookup(name)
	if !ok {
		t.Fatalf("%s isn't registered", name)
	}
	return m.Handle(context.Background(), json.RawMessage(params))
}

func TestSetupFinishMarksSetupDone(t *testing.T) {
	done := false
	h := contractHub()
	h.Setup = fixedSetup{status: hub.SetupStatus{}, done: &done}
	res, err := call(t, h, "setup.finish", "")
	if err != nil {
		t.Fatalf("setup.finish: %v", err)
	}
	if res != nil {
		t.Errorf("result = %v, want nil", res)
	}
	if !done {
		t.Error("setup.finish did not mark setup done")
	}
}

func TestSetupFinishReportsItsError(t *testing.T) {
	h := contractHub()
	h.Setup = fixedSetup{err: errors.New("read-only file system")}
	if _, err := call(t, h, "setup.finish", ""); err == nil || err.Error() != "read-only file system" {
		t.Fatalf("err = %v", err)
	}
}

func TestEnableExtensionAnswersTheNewState(t *testing.T) {
	h := contractHub()
	h.Setup = fixedSetup{status: hub.SetupStatus{
		Extension: hub.ExtStatus{State: hub.ExtEnabled},
	}}
	res, err := call(t, h, "setup.enableExtension", "")
	if err != nil {
		t.Fatalf("setup.enableExtension: %v", err)
	}
	if got, ok := res.(hub.ExtStatus); !ok || got.State != hub.ExtEnabled {
		t.Fatalf("result = %#v", res)
	}
}

// A Shell that can't enable the extension keeps the state and the message
// the Wails Hub shows, so Setup can explain what to do.
func TestEnableExtensionKeepsTheMessageWhenItCannotBeEnabled(t *testing.T) {
	h := contractHub()
	h.Setup = fixedSetup{status: hub.SetupStatus{
		Extension: hub.ExtStatus{State: hub.ExtMissing, Message: "The Dictation GNOME Shell extension is not installed; reinstall the dictation package."},
	}}
	res, err := call(t, h, "setup.enableExtension", "")
	if err != nil {
		t.Fatalf("setup.enableExtension: %v", err)
	}
	got, ok := res.(hub.ExtStatus)
	if !ok || got.State != hub.ExtMissing || got.Message == "" {
		t.Fatalf("result = %#v", res)
	}
}

func TestSetupPlanComesFromTheStages(t *testing.T) {
	res, err := call(t, contractHub(), "setup.plan", "")
	if err != nil {
		t.Fatalf("setup.plan: %v", err)
	}
	plan, ok := res.(hub.SetupPlan)
	if !ok {
		t.Fatalf("result = %#v", res)
	}
	if plan.SpeechCloud || !plan.CleanupCloud || !plan.SpeechDownload {
		t.Fatalf("plan = %#v", plan)
	}
}

// Setup's own methods need hub.Setup; the plan needs the stages. Without
// them the methods are absent, so the Hub API reports "unavailable"
// instead of answering with a guess.
func TestSetupMethodsAreAbsentWithoutTheirParts(t *testing.T) {
	h := contractHub()
	h.Setup, h.Stages = nil, nil
	for _, name := range []string{"setup.status", "setup.finish", "setup.enableExtension", "setup.plan"} {
		if _, ok := testServer(h).Registry().Lookup(name); ok {
			t.Errorf("%s registered without its part", name)
		}
	}
}

// The real hub.Setup and hub.Stages must satisfy the bridge's interfaces:
// the sidecar wires them in (cmd/dictation-hub-bridge).
func TestHubSetupSatisfiesTheBridgeInterfaces(t *testing.T) {
	var _ SetupAPI = (*hub.Setup)(nil)
	var _ MicAPI = (*hub.Setup)(nil)
	var _ SetupPlanAPI = (*hub.Stages)(nil)
}
