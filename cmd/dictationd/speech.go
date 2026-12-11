package main

import (
	"context"
	"errors"
	"fmt"
	"log"

	"github.com/chirag3003/dictation/internal/config"
	"github.com/chirag3003/dictation/internal/dictation"
	"github.com/chirag3003/dictation/internal/keystore"
	"github.com/chirag3003/dictation/internal/models"
	"github.com/chirag3003/dictation/internal/provider"
	"github.com/chirag3003/dictation/internal/stt"
	"github.com/chirag3003/dictation/internal/stt/cloud"
)

// speechStage runs the Speech stage Local or in the Cloud (ADR 0007).
type speechStage struct {
	keys     keystore.Store
	network  cloud.Network
	hotwords func() []stt.Hotword // the Personal dictionary, as the prompt hint
	status   func(provider.Stage, string)
	store    models.Store // where the VAD for Sarvam speech lives

	// pull and loadVAD override the VAD download and loading, for tests.
	pull    func(ctx context.Context, m models.Model) error
	loadVAD func(path string) (func() stt.VAD, error)
}

// vad loads the Silero VAD that splits Sarvam speech, downloading it
// first if it is missing.
func (s speechStage) vad() (func() stt.VAD, error) {
	if !s.store.Installed(models.SileroVAD) {
		pull := s.pull
		if pull == nil {
			pull = func(ctx context.Context, m models.Model) error {
				return s.store.Pull(ctx, m, func(int64, int64) {})
			}
		}
		s.report("downloading the voice-activity model")
		log.Printf("downloading %s for Sarvam speech", models.SileroVAD.ID)
		if err := pull(context.Background(), models.SileroVAD); err != nil {
			return nil, fmt.Errorf("downloading the voice-activity model: %w", err)
		}
	}
	load := s.loadVAD
	if load == nil {
		load = stt.NewSileroVAD
	}
	return load(s.store.FilePath(models.SileroVAD))
}

// cloudEngine builds the Cloud speech engine for c's Speech stage, which
// must be Cloud.
func (s speechStage) cloudEngine(c config.Config) (stt.Engine, error) {
	st := c.Effective(provider.Speech)
	var p provider.Provider
	for _, x := range c.Providers {
		if x.ID == st.Provider {
			p = x
		}
	}
	opts := cloud.Options{Network: s.network}
	if p.SpeechFormat == provider.FormatSarvam {
		// First: choosing Sarvam speech downloads the VAD even when the
		// rest of the stage is not usable yet; a failed download is
		// retried on the next apply.
		var err error
		if opts.VAD, err = s.vad(); err != nil {
			return nil, err
		}
	}
	if s.keys == nil {
		return nil, keystore.ErrUnavailable
	}
	key, err := s.keys.Read(p.ID)
	if err != nil {
		return nil, fmt.Errorf("no key for %s; replace it on Settings → Providers: %w", p.Name, err)
	}
	e, err := cloud.New(p, key, st.Model, opts)
	if err != nil {
		return nil, err
	}
	if hs, ok := e.(stt.HotwordSetter); ok && s.hotwords != nil {
		hs.SetHotwords(s.hotwords())
	}
	return e, nil
}

// apply switches the Service to the Speech stage in c: the Cloud engine,
// freeing the Local one, or back to the Local model.
func (s speechStage) apply(c config.Config, sw *dictation.Switcher) error {
	if c.Effective(provider.Speech).Mode != config.Cloud {
		_, wasCloud := sw.Service.Engine().(stt.Remote)
		err := sw.UseLocal(c.Model) // also drops a pending switch to the Cloud
		if errors.Is(err, dictation.ErrSwitchPending) {
			log.Printf("speech back on this computer with %s from the next Dictation", c.Model)
			s.report("switching to " + c.Model + " after the current Dictation")
			return nil
		}
		if errors.Is(err, dictation.ErrNeedsDownload) {
			if wasCloud {
				log.Printf("Cloud speech stopped; Dictations wait for the %s download", c.Model)
			}
			s.report("needs download: " + err.Error())
			return err
		}
		if err != nil {
			s.report("error: " + err.Error())
			return err
		}
		if wasCloud {
			log.Printf("speech back on this computer with %s", c.Model)
		}
		s.report("")
		return nil
	}
	e, err := s.cloudEngine(c)
	if err != nil {
		s.report("error: " + err.Error())
		return err
	}
	if cur := sw.Service.Engine(); cur.Name() == e.Name() {
		// Same Provider and model: keep it, with the current dictionary.
		e.Close()
		if hs, ok := cur.(stt.HotwordSetter); ok && s.hotwords != nil {
			hs.SetHotwords(s.hotwords())
		}
		s.report("ready (" + cur.(stt.Remote).Where() + ")")
		return nil
	}
	where := e.(stt.Remote).Where()
	if err := sw.UseCloud(e); err != nil {
		if errors.Is(err, dictation.ErrSwitchPending) {
			log.Printf("speech in the Cloud with %s from the next Dictation", where)
			s.report("ready from the next Dictation (" + where + ")")
			return nil
		}
		s.report("error: " + err.Error())
		return err
	}
	log.Printf("speech in the Cloud with %s; Local speech model freed", where)
	s.report("ready (" + where + ")")
	return nil
}

func (s speechStage) report(status string) {
	if s.status != nil {
		s.status(provider.Speech, status)
	}
}
