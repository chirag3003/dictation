package dbusapi

import (
	"errors"
	"fmt"

	"github.com/godbus/dbus/v5"

	"github.com/chirag3003/dictation/internal/config"
	"github.com/chirag3003/dictation/internal/provider"
)

// The stage methods are the same for the Speech and Cleanup stages: each
// is Local, or Cloud on a Provider with a model once the user consented to
// send its data there (ADR 0007).

const errNeedsConsent = Interface + ".Error.NeedsConsent"

// ErrNeedsConsent is returned when a stage would go to a Provider the user
// has not yet agreed to send its data to.
var ErrNeedsConsent = errors.New("needs consent")

// SetStageConfig sets the config file the stage methods read and write.
func (s *Server) SetStageConfig(path string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.stageConfig = path
}

// SetStageStatus records a stage's state for the Hub, such as "ready
// (OpenAI · gpt-4.1-nano)", "loading" or "error: …".
func (s *Server) SetStageStatus(st provider.Stage, status string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.stageStatus == nil {
		s.stageStatus = map[provider.Stage]string{}
	}
	s.stageStatus[st] = status
}

func (m methods) stagePath(stage string) (string, provider.Stage, *dbus.Error) {
	st := provider.Stage(stage)
	if st != provider.Speech && st != provider.Cleanup {
		return "", "", toDBus(fmt.Errorf("unknown stage %q", stage))
	}
	m.s.mu.RLock()
	defer m.s.mu.RUnlock()
	if m.s.stageConfig == "" {
		return "", "", dbus.NewError(errNotReady, []any{"stage settings are unavailable"})
	}
	return m.s.stageConfig, st, nil
}

// GetStage returns a stage's mode ("local" or "cloud"), Provider ID and
// Cloud model, the Provider IDs the user consented to send its data to,
// and its status.
func (m methods) GetStage(stage string) (string, string, string, []string, string, *dbus.Error) {
	path, st, derr := m.stagePath(stage)
	if derr != nil {
		return "", "", "", nil, "", derr
	}
	c, err := config.Load(path)
	if err != nil {
		return "", "", "", nil, "", toDBus(err)
	}
	consented := []string{}
	for _, p := range c.Providers {
		if c.Consented(p.ID, st) {
			consented = append(consented, p.ID)
		}
	}
	s := c.Effective(st)
	m.s.mu.RLock()
	status := m.s.stageStatus[st]
	m.s.mu.RUnlock()
	return string(s.Mode), s.Provider, s.Model, consented, status, nil
}

// SetStage switches a stage between Local and Cloud. Cloud needs a
// Provider with a key, a model, and consent (Error.NeedsConsent). The
// service applies it from the next Dictation.
func (m methods) SetStage(stage, mode, providerID, model string) *dbus.Error {
	path, st, derr := m.stagePath(stage)
	if derr != nil {
		return derr
	}
	s := config.Stage{Mode: config.Mode(mode), Provider: providerID, Model: model}
	if s.Mode == config.Cloud {
		r, derr := m.registry()
		if derr != nil {
			return derr
		}
		p, err := r.Get(providerID)
		if err != nil {
			return providerErr(err)
		}
		if _, err := r.Keys.Read(p.ID); err != nil {
			return toDBus(fmt.Errorf("%s has no key in the keyring; replace its key first", p.Name))
		}
		c, err := config.Load(path)
		if err != nil {
			return toDBus(err)
		}
		if !c.Consented(p.ID, st) {
			return dbus.NewError(errNeedsConsent, []any{"agree to send " + whatIsSent(st) + " to " + p.Name + " first"})
		}
	}
	if err := config.SetStage(path, st, s); err != nil {
		return toDBus(err)
	}
	return m.ReloadConfig()
}

// GiveConsent records the one-time consent to send a stage's data to a
// Provider.
func (m methods) GiveConsent(stage, providerID string) *dbus.Error {
	path, st, derr := m.stagePath(stage)
	if derr != nil {
		return derr
	}
	if r, derr := m.registry(); derr == nil {
		if _, err := r.Get(providerID); err != nil {
			return providerErr(err)
		}
	}
	return toDBus(config.AddConsent(path, providerID, st))
}

// whatIsSent is what leaves the machine when stage runs in the Cloud.
func whatIsSent(st provider.Stage) string {
	if st == provider.Speech {
		return "your audio"
	}
	return "your Transcript text"
}

// StageInfo is a stage as the service reports it.
type StageInfo struct {
	Stage     config.Stage
	Consented []string // Provider IDs the user agreed to send to
	Status    string
}

func fromStageDBus(err error) error {
	var derr dbus.Error
	if errors.As(err, &derr) && derr.Name == errNeedsConsent {
		msg := ErrNeedsConsent.Error()
		if len(derr.Body) > 0 {
			msg, _ = derr.Body[0].(string)
		}
		return &wrapped{msg, ErrNeedsConsent}
	}
	return fromProviderDBus(err)
}

// Stage reports a stage's settings and status.
func (c *Client) Stage(st provider.Stage) (StageInfo, error) {
	var mode, prov, model, status string
	var consented []string
	err := c.call("GetStage", string(st)).Store(&mode, &prov, &model, &consented, &status)
	if err != nil {
		return StageInfo{}, fromStageDBus(err)
	}
	return StageInfo{Stage: config.Stage{Mode: config.Mode(mode), Provider: prov, Model: model},
		Consented: consented, Status: status}, nil
}

// SetStage switches a stage between Local and Cloud.
func (c *Client) SetStage(st provider.Stage, s config.Stage) error {
	return fromStageDBus(c.call("SetStage", string(st), string(s.Mode), s.Provider, s.Model).Err)
}

// GiveConsent records consent to send a stage's data to a Provider.
func (c *Client) GiveConsent(st provider.Stage, providerID string) error {
	return fromStageDBus(c.call("GiveConsent", string(st), providerID).Err)
}
