package config

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/chirag3003/dictation/internal/provider"
)

// Mode is where a stage's model runs.
type Mode string

const (
	Local Mode = "local"
	Cloud Mode = "cloud"
)

// Stage is one stage's model choice: Local, or Cloud on a Provider with a
// model. The same shape serves the Speech and Cleanup stages.
type Stage struct {
	Mode     Mode
	Provider string // Provider ID, for Cloud
	Model    string // the Provider's model ID, for Cloud
}

// stageKeys are a stage's config keys: mode, Provider and Cloud model.
func stageKeys(st provider.Stage) (mode, prov, model string) {
	s := string(st)
	return s + "_mode", s + "_provider", s + "_cloud_model"
}

// Stage returns the stage as configured, which may not be usable; see
// Effective.
func (c Config) Stage(st provider.Stage) Stage {
	var s Stage
	switch st {
	case provider.Speech:
		s = Stage{Mode(c.SpeechMode), c.SpeechProvider, c.SpeechCloudModel}
	case provider.Cleanup:
		s = Stage{Mode(c.CleanupMode), c.CleanupProvider, c.CleanupCloudModel}
	}
	if s.Mode != Cloud {
		s.Mode = Local
	}
	return s
}

// Consented reports whether the user agreed to send stage's data to the
// Provider with id.
func (c Config) Consented(id string, st provider.Stage) bool {
	return slices.Contains(c.CloudConsent, id+"/"+string(st))
}

// StageName is how a stage's model is named to the user.
func StageName(st provider.Stage) string {
	if st == provider.Speech {
		return "the Speech model"
	}
	return "the Cleanup model"
}

// CloudReady says why the stage cannot run in the Cloud as configured:
// it needs a known Provider, a model and the user's consent. nil means it
// can (the key is checked by the service).
func (c Config) CloudReady(st provider.Stage) error {
	s := c.Stage(st)
	name := strings.ToUpper(string(st[:1])) + string(st[1:])
	switch {
	case s.Provider == "" || !slices.ContainsFunc(c.Providers, func(p provider.Provider) bool { return p.ID == s.Provider }):
		return fmt.Errorf("%s stays Local: choose a Provider for it in the Hub first", name)
	case strings.TrimSpace(s.Model) == "":
		return fmt.Errorf("%s stays Local: choose a model for it in the Hub first", name)
	case !c.Consented(s.Provider, st):
		return fmt.Errorf("%s stays Local: agree to send its data to the Provider in the Hub first", name)
	}
	return nil
}

// Effective is the stage as it runs: Cloud only when CloudReady, else
// Local.
func (c Config) Effective(st provider.Stage) Stage {
	s := c.Stage(st)
	if s.Mode == Cloud && c.CloudReady(st) != nil {
		s.Mode = Local
	}
	return s
}

// StageUsing names the stage that runs in the Cloud on the Provider with
// id ("the Cleanup model"), or "" when none does: the Registry's InUse.
func (c Config) StageUsing(id string) string {
	for _, st := range []provider.Stage{provider.Speech, provider.Cleanup} {
		if s := c.Stage(st); s.Mode == Cloud && s.Provider == id {
			return StageName(st)
		}
	}
	return ""
}

// SetStage persists the stage's mode, Provider and model. A Cloud stage
// must be ready (see CloudReady), or nothing is written. Cloud Cleanup
// also turns on the LLM pass and Formatting, which need no GPU there.
func SetStage(path string, st provider.Stage, s Stage) error {
	if st != provider.Speech && st != provider.Cleanup {
		return fmt.Errorf("unknown stage %q", st)
	}
	if s.Mode != Cloud {
		s.Mode = Local
	}
	c, err := Load(path)
	if err != nil {
		return err
	}
	mode, prov, model := stageKeys(st)
	if st == provider.Speech {
		c.SpeechProvider, c.SpeechCloudModel = s.Provider, strings.TrimSpace(s.Model)
	} else {
		c.CleanupProvider, c.CleanupCloudModel = s.Provider, strings.TrimSpace(s.Model)
	}
	if s.Mode == Cloud {
		if err := c.CloudReady(st); err != nil {
			return err
		}
	}
	if err := Set(path, prov, s.Provider); err != nil {
		return err
	}
	if err := Set(path, model, strings.TrimSpace(s.Model)); err != nil {
		return err
	}
	if err := Set(path, mode, string(s.Mode)); err != nil {
		return err
	}
	if st == provider.Cleanup && s.Mode == Cloud {
		if err := Set(path, "cleanup_llm", "true"); err != nil {
			return err
		}
		return Set(path, "formatting", "true")
	}
	return nil
}

// AddConsent records the one-time consent to send stage's data to the
// Provider with id.
func AddConsent(path, id string, st provider.Stage) error {
	if id == "" {
		return errors.New("no Provider given")
	}
	c, err := Load(path)
	if err != nil {
		return err
	}
	if c.Consented(id, st) {
		return nil
	}
	list := append(c.CloudConsent, id+"/"+string(st))
	q := make([]string, len(list))
	for i, v := range list {
		q[i] = strconv.Quote(v)
	}
	return setLine(path, "cloud_consent", "cloud_consent = ["+strings.Join(q, ", ")+"]", nil)
}
