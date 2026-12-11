package main

import (
	"errors"
	"fmt"
	"log"

	"github.com/chirag3003/dictation/internal/config"
	"github.com/chirag3003/dictation/internal/dictation"
	"github.com/chirag3003/dictation/internal/keystore"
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
	if s.keys == nil {
		return nil, keystore.ErrUnavailable
	}
	key, err := s.keys.Read(p.ID)
	if err != nil {
		return nil, fmt.Errorf("no key for %s; replace it on the Providers page: %w", p.Name, err)
	}
	e, err := cloud.New(p, key, st.Model, cloud.Options{Network: s.network})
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
		if _, ok := sw.Service.Engine().(stt.Remote); !ok {
			s.report("")
			return nil
		}
		if err := sw.UseLocal(c.Model); err != nil {
			s.report("error: " + err.Error())
			return err
		}
		log.Printf("speech back on this computer with %s", c.Model)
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
	if err := sw.UseCloud(e); err != nil {
		if errors.Is(err, dictation.ErrBusy) {
			err = errors.New("a Dictation is in progress; Cloud speech starts from the next one after a config reload")
		}
		s.report("error: " + err.Error())
		return err
	}
	where := e.(stt.Remote).Where()
	log.Printf("speech in the Cloud with %s; Local speech model freed", where)
	s.report("ready (" + where + ")")
	return nil
}

func (s speechStage) report(status string) {
	if s.status != nil {
		s.status(provider.Speech, status)
	}
}
