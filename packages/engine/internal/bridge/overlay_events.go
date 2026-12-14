package bridge

import (
	"encoding/json"
	"errors"

	"github.com/chirag3003/dictation/internal/dictation"
	"github.com/chirag3003/dictation/internal/ipc"
)

func (s *Server) handleInternal(method string, params json.RawMessage) (any, error, bool) {
	switch method {
	case "service.setPaused":
		if s.ctrl == nil {
			return nil, errors.New("service control unavailable"), true
		}
		var p struct {
			On bool `json:"on"`
		}
		if err := json.Unmarshal(params, &p); err != nil {
			return nil, err, true
		}
		return map[string]any{}, s.ctrl.SetPaused(p.On), true
	case "service.shutdown":
		if s.ctrl == nil {
			return nil, errors.New("service control unavailable"), true
		}
		return map[string]any{}, s.ctrl.Shutdown(), true
	default:
		return nil, nil, false
	}
}

// OverlayEvents returns ipc.ServiceEvents that forward live Dictation and
// service notifications over stdout to the Tauri shell for the Overlay and
// system tray (ADR 0010).
func (s *Server) OverlayEvents() ipc.ServiceEvents {
	return ipc.ServiceEvents{
		Events: dictation.Events{
			StateChanged: func(st dictation.State) {
				s.Emit(map[string]any{"type": "overlay.state", "state": string(st)})
			},
			Level: func(rms float64) {
				s.Emit(map[string]any{"type": "overlay.level", "rms": rms})
			},
			LiveText: func(text string) {
				s.Emit(map[string]any{"type": "overlay.liveText", "text": text})
			},
			Finished: func(r dictation.Result) {
				s.Emit(map[string]any{
					"type":            "overlay.finished",
					"id":              r.ID,
					"text":            r.Text,
					"insertionMethod": r.InsertionMethod,
				})
				s.Emit(HistoryChanged{Type: "history.changed"})
			},
			CloudChosen: func(speech, cleanup string) {
				s.Emit(map[string]any{"type": "overlay.cloud", "speech": speech, "cleanup": cleanup})
			},
			Error: func(code, msg string) {
				s.Emit(map[string]any{"type": "overlay.error", "code": code, "message": msg})
			},
		},
		StyleChosen: func(name string) {
			s.Emit(map[string]any{"type": "overlay.style", "name": name})
		},
		ModelChanged: func(id string) {
			s.Emit(map[string]any{"type": "models.changed", "id": id})
			s.Emit(SettingsChanged{Type: "settings.changed"})
		},
		ConfigChanged: func() {
			s.Emit(SettingsChanged{Type: "settings.changed"})
		},
	}
}

