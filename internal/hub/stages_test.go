package hub

import (
	"errors"
	"strings"
	"testing"

	"github.com/chirag3003/dictation/internal/config"
	"github.com/chirag3003/dictation/internal/dbusapi"
	"github.com/chirag3003/dictation/internal/provider"
)

// fakeStageService keeps stages in memory, refusing Cloud without consent
// as the service does.
type fakeStageService struct {
	fakeProviderService
	stages    map[provider.Stage]config.Stage
	consented map[string]bool
	status    string
}

func (f *fakeStageService) Stage(st provider.Stage) (dbusapi.StageInfo, error) {
	var ids []string
	for _, p := range f.ps {
		if f.consented[p.ID+"/"+string(st)] {
			ids = append(ids, p.ID)
		}
	}
	s := f.stages[st]
	if s.Mode == "" {
		s.Mode = config.Local
	}
	return dbusapi.StageInfo{Stage: s, Consented: ids, Status: f.status}, nil
}

func (f *fakeStageService) SetStage(st provider.Stage, s config.Stage) error {
	if s.Mode == config.Cloud && !f.consented[s.Provider+"/"+string(st)] {
		return dbusapi.ErrNeedsConsent
	}
	f.stages[st] = s
	return nil
}

func (f *fakeStageService) GiveConsent(st provider.Stage, id string) error {
	f.consented[id+"/"+string(st)] = true
	return nil
}

func newFakeStages() *fakeStageService {
	return &fakeStageService{
		fakeProviderService: fakeProviderService{keys: map[string]string{},
			ps: []provider.Provider{{ID: "openai-1", Name: "OpenAI", Preset: provider.OpenAI}}},
		stages: map[provider.Stage]config.Stage{}, consented: map[string]bool{},
	}
}

func TestStagePageSaysWhatIsSentAndRecommendsAModel(t *testing.T) {
	f := newFakeStages()
	pg, err := NewStages(f).Page("cleanup")
	if err != nil {
		t.Fatal(err)
	}
	if pg.Mode != "local" || pg.Label != "Cleanup" || !strings.Contains(pg.WhatIsSent, "Transcript text") {
		t.Fatalf("page = %+v", pg)
	}
	if len(pg.Providers) != 1 || pg.Providers[0].Recommended != "gpt-4.1-nano" || pg.Providers[0].Consented {
		t.Fatalf("providers = %+v", pg.Providers)
	}
	sp, _ := NewStages(f).Page("speech")
	if !strings.Contains(sp.WhatIsSent, "audio") || sp.Providers[0].Recommended != "gpt-4o-mini-transcribe" {
		t.Fatalf("speech page = %+v", sp)
	}
}

func TestStageSetAsksForConsentThenGoesCloud(t *testing.T) {
	f := newFakeStages()
	s := NewStages(f)
	if _, err := s.Set("cleanup", "cloud", "openai-1", ""); err == nil || !strings.Contains(err.Error(), "model") {
		t.Fatalf("Set without a model = %v", err)
	}
	if _, err := s.Set("cleanup", "cloud", "openai-1", "gpt-4.1-nano"); !errors.Is(err, dbusapi.ErrNeedsConsent) {
		t.Fatalf("Set without consent = %v", err)
	}
	if err := s.Consent("cleanup", "openai-1"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Set("cleanup", "cloud", "openai-1", "typed-model"); err != nil {
		t.Fatal(err)
	}
	if pg, _ := s.Page("cleanup"); pg.Mode != "cloud" || pg.Model != "typed-model" || !pg.Providers[0].Consented {
		t.Fatalf("page = %+v", pg)
	}
	if _, err := s.Set("sky", "cloud", "openai-1", "m"); err == nil {
		t.Fatal("unknown stage accepted")
	}
}
