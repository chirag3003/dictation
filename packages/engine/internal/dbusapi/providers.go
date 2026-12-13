package dbusapi

import (
	"context"
	"errors"
	"time"

	"github.com/godbus/dbus/v5"

	"github.com/chirag3003/dictation/internal/ipc"
	"github.com/chirag3003/dictation/internal/keystore"
	"github.com/chirag3003/dictation/internal/provider"
)

const (
	errNoKeyring = Interface + ".Error.NoKeyring"
	errInUse     = Interface + ".Error.InUse"
)

var (
	// ErrNoKeyring is returned when a key cannot be saved because there is
	// no working desktop keyring.
	ErrNoKeyring = ipc.ErrNoKeyring
	// ErrProviderInUse is returned when removing a Provider a stage uses.
	ErrProviderInUse = ipc.ErrProviderInUse
)

// providerTimeout bounds a key check or model listing.
const providerTimeout = 20 * time.Second

// SetProviders exposes r through the Provider methods. Keys go in through
// AddProvider and ReplaceProviderKey and are never sent back out.
func (s *Server) SetProviders(r *provider.Registry) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.providers = r
}

// wireProvider is a provider.Provider on the bus: (sssss) — id, name,
// preset, base URL, speech format.
type wireProvider struct {
	ID, Name, Preset, BaseURL, SpeechFormat string
}

// wirePreset is a provider.Preset on the bus: (ssssss) — id, name, base
// URL, speech format, recommended Speech model, recommended Cleanup model.
type wirePreset struct {
	ID, Name, BaseURL, SpeechFormat, Speech, Cleanup string
}

func (m methods) registry() (*provider.Registry, *dbus.Error) {
	m.s.mu.RLock()
	defer m.s.mu.RUnlock()
	if m.s.providers == nil {
		return nil, dbus.NewError(errNotReady, []any{"Providers are unavailable"})
	}
	return m.s.providers, nil
}

func providerErr(err error) *dbus.Error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, keystore.ErrUnavailable):
		return dbus.NewError(errNoKeyring, []any{err.Error()})
	case errors.Is(err, provider.ErrInUse):
		return dbus.NewError(errInUse, []any{err.Error()})
	}
	return toDBus(err)
}

func errText(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

// ListProviders returns the Providers, without keys.
func (m methods) ListProviders() ([]wireProvider, *dbus.Error) {
	r, derr := m.registry()
	if derr != nil {
		return nil, derr
	}
	ps, err := r.List()
	if err != nil {
		return nil, toDBus(err)
	}
	out := []wireProvider{}
	for _, p := range ps {
		out = append(out, wireProvider{p.ID, p.Name, string(p.Preset), p.BaseURL, string(p.SpeechFormat)})
	}
	return out, nil
}

// ListProviderPresets returns the Provider presets, Custom last.
func (m methods) ListProviderPresets() ([]wirePreset, *dbus.Error) {
	out := []wirePreset{}
	for _, p := range provider.Presets() {
		out = append(out, wirePreset{string(p.ID), p.Name, p.BaseURL, string(p.SpeechFormat),
			p.Recommended[provider.Speech], p.Recommended[provider.Cleanup]})
	}
	return out, nil
}

// AddProvider sets up a Provider and saves key in the keyring, then
// checks the key by listing models. It returns the new ID and the failed
// check's message ("" when the key works): a failed check still adds the
// Provider. With no keyring nothing is added (Error.NoKeyring).
func (m methods) AddProvider(preset, name, baseURL, key string) (string, string, *dbus.Error) {
	r, derr := m.registry()
	if derr != nil {
		return "", "", derr
	}
	ctx, cancel := context.WithTimeout(context.Background(), providerTimeout)
	defer cancel()
	p, check, err := r.Add(ctx, provider.PresetID(preset), name, baseURL, key)
	if err != nil {
		return "", "", providerErr(err)
	}
	m.s.emit("ProvidersChanged")
	return p.ID, errText(check), nil
}

// ReplaceProviderKey stores a new key and checks it, as AddProvider does.
func (m methods) ReplaceProviderKey(id, key string) (string, *dbus.Error) {
	r, derr := m.registry()
	if derr != nil {
		return "", derr
	}
	ctx, cancel := context.WithTimeout(context.Background(), providerTimeout)
	defer cancel()
	check, err := r.ReplaceKey(ctx, id, key)
	if err != nil {
		return "", providerErr(err)
	}
	m.s.emit("ProvidersChanged")
	return errText(check), nil
}

// RemoveProvider deletes a Provider and its key (Error.InUse while a
// stage uses it).
func (m methods) RemoveProvider(id string) *dbus.Error {
	r, derr := m.registry()
	if derr != nil {
		return derr
	}
	if err := r.Remove(id); err != nil {
		return providerErr(err)
	}
	m.s.emit("ProvidersChanged")
	return nil
}

// TestProvider checks the stored key again; it returns the Provider's
// error message, "" when the key works.
func (m methods) TestProvider(id string) (string, *dbus.Error) {
	r, derr := m.registry()
	if derr != nil {
		return "", derr
	}
	ctx, cancel := context.WithTimeout(context.Background(), providerTimeout)
	defer cancel()
	err := r.Test(ctx, id)
	if errors.Is(err, provider.ErrNotFound) || errors.Is(err, keystore.ErrUnavailable) {
		return "", providerErr(err)
	}
	return errText(err), nil
}

// ListProviderModels lists a Provider's model IDs for stage ("speech" or
// "cleanup").
func (m methods) ListProviderModels(id, stage string) ([]string, *dbus.Error) {
	r, derr := m.registry()
	if derr != nil {
		return nil, derr
	}
	ctx, cancel := context.WithTimeout(context.Background(), providerTimeout)
	defer cancel()
	ms, err := r.ListModels(ctx, id, provider.Stage(stage))
	if err != nil {
		return nil, providerErr(err)
	}
	return ms, nil
}

func fromProviderDBus(err error) error {
	var derr dbus.Error
	if errors.As(err, &derr) {
		msg := derr.Name
		if len(derr.Body) > 0 {
			if s, ok := derr.Body[0].(string); ok {
				msg = s
			}
		}
		switch derr.Name {
		case errNoKeyring:
			return &wrapped{msg, ErrNoKeyring}
		case errInUse:
			return &wrapped{msg, ErrProviderInUse}
		}
	}
	return fromDBus(err)
}

// wrapped keeps the service's message while matching a sentinel.
type wrapped struct {
	msg string
	err error
}

func (w *wrapped) Error() string { return w.msg }
func (w *wrapped) Unwrap() error { return w.err }

// Providers lists the Providers, without keys.
func (c *Client) Providers() ([]provider.Provider, error) {
	var ws []wireProvider
	if err := c.call("ListProviders").Store(&ws); err != nil {
		return nil, fromProviderDBus(err)
	}
	out := make([]provider.Provider, len(ws))
	for i, w := range ws {
		out[i] = provider.Provider{ID: w.ID, Name: w.Name, Preset: provider.PresetID(w.Preset),
			BaseURL: w.BaseURL, SpeechFormat: provider.SpeechFormat(w.SpeechFormat)}
	}
	return out, nil
}

// ProviderPresets lists the Provider presets.
func (c *Client) ProviderPresets() ([]provider.Preset, error) {
	var ws []wirePreset
	if err := c.call("ListProviderPresets").Store(&ws); err != nil {
		return nil, fromProviderDBus(err)
	}
	out := make([]provider.Preset, len(ws))
	for i, w := range ws {
		rec := map[provider.Stage]string{}
		if w.Speech != "" {
			rec[provider.Speech] = w.Speech
		}
		if w.Cleanup != "" {
			rec[provider.Cleanup] = w.Cleanup
		}
		out[i] = provider.Preset{ID: provider.PresetID(w.ID), Name: w.Name, BaseURL: w.BaseURL,
			SpeechFormat: provider.SpeechFormat(w.SpeechFormat), Recommended: rec}
	}
	return out, nil
}

// AddProvider adds a Provider; check is the failed key check's message,
// "" when the key works.
func (c *Client) AddProvider(preset provider.PresetID, name, baseURL, key string) (id, check string, err error) {
	err = c.call("AddProvider", string(preset), name, baseURL, key).Store(&id, &check)
	return id, check, fromProviderDBus(err)
}

// ReplaceProviderKey stores a new key; check is as for AddProvider.
func (c *Client) ReplaceProviderKey(id, key string) (check string, err error) {
	err = c.call("ReplaceProviderKey", id, key).Store(&check)
	return check, fromProviderDBus(err)
}

// RemoveProvider deletes a Provider and its key.
func (c *Client) RemoveProvider(id string) error {
	return fromProviderDBus(c.call("RemoveProvider", id).Err)
}

// TestProvider checks a Provider's key; check is as for AddProvider.
func (c *Client) TestProvider(id string) (check string, err error) {
	err = c.call("TestProvider", id).Store(&check)
	return check, fromProviderDBus(err)
}

// ProviderModels lists a Provider's model IDs for stage.
func (c *Client) ProviderModels(id string, stage provider.Stage) ([]string, error) {
	var ms []string
	err := c.call("ListProviderModels", id, string(stage)).Store(&ms)
	return ms, fromProviderDBus(err)
}
