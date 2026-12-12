package bridge

import (
	"context"

	"github.com/chirag3003/dictation/internal/hub"
)

// SetupAPI is hub.Setup, the part first-run Setup uses: the state the Hub
// opens on, the "setup done" flag, and enabling the GNOME Shell
// extension. The mic test is MicAPI (settings_methods.go), which hub.Setup
// also serves.
type SetupAPI interface {
	Status() hub.SetupStatus
	MarkDone() error
	EnableExtension() (hub.ExtStatus, error)
}

// SetupPlanAPI is hub.Stages's SetupPlan: what Setup's model step still
// has to download, given where each stage runs. It is served by the same
// hub.Stages as the Local/Cloud switches.
type SetupPlanAPI interface {
	SetupPlan() (hub.SetupPlan, error)
}

// registerSetupMethods registers first-run Setup's methods. Each part may
// be missing (no GNOME Shell, no service), in which case the Hub API
// reports the same "unavailable" the Wails Hub reports.
func registerSetupMethods(r *Registry, h Hub) {
	if s := h.Setup; s != nil {
		DeclareVoid(r, "setup.status", true, func(context.Context) (hub.SetupStatus, error) {
			return s.Status(), nil
		})
		DeclareVoid(r, "setup.finish", false, func(context.Context) (any, error) {
			return nil, s.MarkDone()
		})
		// Not read-only: it changes the user's GNOME Shell session, so
		// the e2e smoke test leaves it alone.
		DeclareVoid(r, "setup.enableExtension", false, func(context.Context) (hub.ExtStatus, error) {
			return s.EnableExtension()
		})
	}
	if s := h.Stages; s != nil {
		DeclareVoid(r, "setup.plan", true, func(context.Context) (hub.SetupPlan, error) {
			return s.SetupPlan()
		})
	}
}
