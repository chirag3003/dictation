package hub

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/chirag3003/dictation/internal/config"
	"github.com/chirag3003/dictation/internal/dbusapi"
	"github.com/chirag3003/dictation/internal/provider"
)

// StageService is the part of the background service a stage's
// Local/Cloud switch uses: in practice a *dbusapi.Client.
type StageService interface {
	Providers() ([]provider.Provider, error)
	Stage(st provider.Stage) (dbusapi.StageInfo, error)
	SetStage(st provider.Stage, s config.Stage) error
	GiveConsent(st provider.Stage, providerID string) error
}

// StageProvider is a Provider as a stage's picker sees it.
type StageProvider struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	PresetName  string `json:"presetName"`
	Recommended string `json:"recommended"` // the preset's model for the stage, "" for none
	Consented   bool   `json:"consented"`   // the user agreed to send the stage's data to it
}

// StagePage is one stage's switch: the same for Speech and Cleanup.
type StagePage struct {
	Stage      string          `json:"stage"` // "speech" or "cleanup"
	Label      string          `json:"label"` // "Speech" or "Cleanup"
	Mode       string          `json:"mode"`  // "local" or "cloud"
	Provider   string          `json:"provider"`
	Model      string          `json:"model"`
	WhatIsSent string          `json:"whatIsSent"` // for the consent dialog
	Status     string          `json:"status"`     // "ready (…)" or "error: …" while Cloud
	Providers  []StageProvider `json:"providers"`
}

// Stages backs the Local/Cloud switch of each stage.
type Stages struct{ svc StageService }

// NewStages returns the switch's logic; svc is nil without a session bus.
func NewStages(svc StageService) *Stages { return &Stages{svc: svc} }

func stageOf(stage string) (provider.Stage, error) {
	st := provider.Stage(stage)
	if st != provider.Speech && st != provider.Cleanup {
		return "", fmt.Errorf("unknown stage %q", stage)
	}
	return st, nil
}

// WhatIsSent says what leaves the computer when stage runs in the Cloud.
func WhatIsSent(st provider.Stage) string {
	if st == provider.Speech {
		return "The audio of every Dictation is sent to the Provider after you stop speaking."
	}
	return "The Transcript text of every Dictation, and the Style's instructions, are sent to the Provider to clean up."
}

func (s *Stages) service() (StageService, error) {
	if s.svc == nil {
		return nil, errors.New("the background service is unreachable: there is no session bus")
	}
	return s.svc, nil
}

// Page returns a stage's switch.
func (s *Stages) Page(stage string) (StagePage, error) {
	st, err := stageOf(stage)
	if err != nil {
		return StagePage{}, err
	}
	pg := StagePage{Stage: stage, Label: strings.ToUpper(stage[:1]) + stage[1:], Mode: string(config.Local),
		WhatIsSent: WhatIsSent(st), Providers: []StageProvider{}}
	svc, err := s.service()
	if err != nil {
		return pg, err
	}
	info, err := svc.Stage(st)
	if err != nil {
		return pg, explain(err)
	}
	ps, err := svc.Providers()
	if err != nil {
		return pg, explain(err)
	}
	pg.Mode, pg.Provider, pg.Model = string(info.Stage.Mode), info.Stage.Provider, info.Stage.Model
	if info.Stage.Mode == config.Cloud {
		pg.Status = info.Status
	}
	for _, p := range ps {
		pg.Providers = append(pg.Providers, StageProvider{ID: p.ID, Name: p.Name, PresetName: presetName(p.Preset),
			Recommended: p.Recommended(st), Consented: slices.Contains(info.Consented, p.ID)})
	}
	return pg, nil
}

// Set switches a stage to mode ("local" or "cloud") with a Provider and
// a model, listed or typed. Going Cloud without consent fails with
// dbusapi.ErrNeedsConsent: ask, then call Consent and Set again.
func (s *Stages) Set(stage, mode, providerID, model string) (Result, error) {
	st, err := stageOf(stage)
	if err != nil {
		return Result{}, err
	}
	c := config.Stage{Mode: config.Mode(mode), Provider: providerID, Model: strings.TrimSpace(model)}
	if c.Mode == config.Cloud {
		switch {
		case c.Provider == "":
			return Result{}, errors.New("choose a Provider first")
		case c.Model == "":
			return Result{}, errors.New("choose or type a model first")
		}
	}
	svc, err := s.service()
	if err != nil {
		return Result{}, err
	}
	if err := svc.SetStage(st, c); err != nil {
		return Result{}, explain(err)
	}
	return Result{Applied: true, Note: "Applies from your next dictation"}, nil
}

// Consent records the user's one-time agreement to send stage's data to
// the Provider.
func (s *Stages) Consent(stage, providerID string) error {
	st, err := stageOf(stage)
	if err != nil {
		return err
	}
	svc, err := s.service()
	if err != nil {
		return err
	}
	return explain(svc.GiveConsent(st, providerID))
}

// SetupPlan is what first-run setup still has to download, given where
// each stage runs. A stage counts as Cloud only when it can run there: a
// Provider, a model and the user's consent.
type SetupPlan struct {
	SpeechCloud    bool `json:"speechCloud"`
	CleanupCloud   bool `json:"cleanupCloud"`
	SpeechDownload bool `json:"speechDownload"` // the speech model is still needed
}

// SetupPlan reads the stages. Without the service it assumes the default
// offline path, which needs the speech download.
func (s *Stages) SetupPlan() (SetupPlan, error) {
	plan := SetupPlan{SpeechDownload: true}
	svc, err := s.service()
	if err != nil {
		return plan, err
	}
	cloud := func(st provider.Stage) (bool, error) {
		info, err := svc.Stage(st)
		if err != nil {
			return false, explain(err)
		}
		c := info.Stage
		return c.Mode == config.Cloud && c.Provider != "" && strings.TrimSpace(c.Model) != "" &&
			slices.Contains(info.Consented, c.Provider), nil
	}
	if plan.SpeechCloud, err = cloud(provider.Speech); err != nil {
		return plan, err
	}
	if plan.CleanupCloud, err = cloud(provider.Cleanup); err != nil {
		return plan, err
	}
	plan.SpeechDownload = !plan.SpeechCloud
	return plan, nil
}
