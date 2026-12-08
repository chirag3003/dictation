package dbusapi

import (
	"errors"

	"github.com/godbus/dbus/v5"

	"github.com/chirag3003/dictation/internal/dictation"
)

const errBusy = Interface + ".Error.Busy"

// ErrBusy is returned by UseModel while a Dictation is in progress.
var ErrBusy = dictation.ErrBusy

// ModelSwitcher lists and switches speech models: in practice a
// *dictation.Switcher.
type ModelSwitcher interface {
	Models() []dictation.ModelInfo
	Use(id string) error
	// Reload loads the current model again, applying the Personal
	// dictionary.
	Reload() error
}

// SetModels exposes w through the model methods.
func (s *Server) SetModels(w ModelSwitcher) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.models = w
}

// wireModel is a dictation.ModelInfo on the bus: (ssbbb) — id, name,
// installed, streaming, selected.
type wireModel struct {
	ID        string
	Name      string
	Installed bool
	Streaming bool
	Selected  bool
}

func (m methods) switcher() (ModelSwitcher, *dbus.Error) {
	if _, derr := m.backend(); derr != nil {
		return nil, derr
	}
	m.s.mu.RLock()
	defer m.s.mu.RUnlock()
	if m.s.models == nil {
		return nil, dbus.NewError(errNotReady, []any{"model switching is unavailable"})
	}
	return m.s.models, nil
}

// ListModels returns the selectable speech models.
func (m methods) ListModels() ([]wireModel, *dbus.Error) {
	w, derr := m.switcher()
	if derr != nil {
		return nil, derr
	}
	out := []wireModel{}
	for _, i := range w.Models() {
		out = append(out, wireModel(i))
	}
	return out, nil
}

// UseModel loads another speech model and switches to it; the choice
// persists. It emits ModelChanged on success.
func (m methods) UseModel(id string) *dbus.Error {
	w, derr := m.switcher()
	if derr != nil {
		return derr
	}
	if err := w.Use(id); err != nil {
		// Use may have switched before failing (e.g. saving the selection
		// failed): announce the switch so clients do not show a stale model.
		if selected(w) == id {
			m.s.emit("ModelChanged", id)
		}
		if errors.Is(err, dictation.ErrBusy) {
			return dbus.NewError(errBusy, []any{err.Error()})
		}
		return toDBus(err)
	}
	m.s.emit("ModelChanged", id)
	return nil
}

func selected(w ModelSwitcher) string {
	for _, i := range w.Models() {
		if i.Selected {
			return i.ID
		}
	}
	return ""
}

// ReloadDictionary reloads the speech model so a changed Personal
// dictionary takes effect without a restart.
func (m methods) ReloadDictionary() *dbus.Error {
	w, derr := m.switcher()
	if derr != nil {
		return derr
	}
	if err := w.Reload(); err != nil {
		if errors.Is(err, dictation.ErrBusy) {
			return dbus.NewError(errBusy, []any{err.Error()})
		}
		return toDBus(err)
	}
	return nil
}

// Models lists the selectable speech models.
func (c *Client) Models() ([]dictation.ModelInfo, error) {
	var ws []wireModel
	if err := c.call("ListModels").Store(&ws); err != nil {
		return nil, fromDBus(err)
	}
	out := make([]dictation.ModelInfo, len(ws))
	for i, w := range ws {
		out[i] = dictation.ModelInfo(w)
	}
	return out, nil
}

// UseModel switches the service to another speech model.
func (c *Client) UseModel(id string) error {
	err := c.call("UseModel", id).Err
	var derr dbus.Error
	if errors.As(err, &derr) && derr.Name == errBusy {
		return ErrBusy
	}
	return fromDBus(err)
}

// ReloadDictionary makes the service apply the Personal dictionary.
func (c *Client) ReloadDictionary() error {
	err := c.call("ReloadDictionary").Err
	var derr dbus.Error
	if errors.As(err, &derr) && derr.Name == errBusy {
		return ErrBusy
	}
	return fromDBus(err)
}
