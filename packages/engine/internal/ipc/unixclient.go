package ipc

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"sync"
	"sync/atomic"
	"time"

	"github.com/chirag3003/dictation/internal/config"
	"github.com/chirag3003/dictation/internal/dictation"
	"github.com/chirag3003/dictation/internal/history"
	"github.com/chirag3003/dictation/internal/provider"
)

type rpcEnvelope struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      *int64          `json:"id,omitempty"`
	Method  string          `json:"method,omitempty"`
	Params  json.RawMessage `json:"params,omitempty"`
	Result  json.RawMessage `json:"result,omitempty"`
	Error   *rpcError       `json:"error,omitempty"`
}

type subscriber struct {
	id int64
	ch chan rpcEnvelope
}

// UnixClient talks to the background service over a Unix domain socket.
type UnixClient struct {
	conn net.Conn
	wmu  sync.Mutex

	nextID atomic.Int64

	mu      sync.Mutex
	pending map[int64]chan rpcEnvelope
	subs    map[int64]*subscriber
	closed  bool
	closeCh chan struct{}
}

// DialUnix connects to a UnixServer at socketPath.
func DialUnix(socketPath string) (*UnixClient, error) {
	conn, err := net.DialTimeout("unix", socketPath, 2*time.Second)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrServiceDown, err)
	}
	c := &UnixClient{
		conn:    conn,
		pending: make(map[int64]chan rpcEnvelope),
		subs:    make(map[int64]*subscriber),
		closeCh: make(chan struct{}),
	}
	go c.readLoop()
	return c, nil
}

// Close closes the underlying socket connection.
func (c *UnixClient) Close() error {
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return nil
	}
	c.closed = true
	close(c.closeCh)
	for id, ch := range c.pending {
		close(ch)
		delete(c.pending, id)
	}
	c.mu.Unlock()
	return c.conn.Close()
}

func (c *UnixClient) readLoop() {
	defer c.Close()
	sc := bufio.NewScanner(c.conn)
	sc.Buffer(make([]byte, 64*1024), 4*1024*1024)
	for sc.Scan() {
		line := sc.Bytes()
		if len(line) == 0 {
			continue
		}
		var env rpcEnvelope
		if err := json.Unmarshal(line, &env); err != nil {
			continue
		}
		if env.ID != nil {
			c.mu.Lock()
			ch, ok := c.pending[*env.ID]
			if ok {
				delete(c.pending, *env.ID)
			}
			c.mu.Unlock()
			if ok {
				ch <- env
			}
			continue
		}
		if env.Method != "" {
			c.mu.Lock()
			subs := make([]*subscriber, 0, len(c.subs))
			for _, sub := range c.subs {
				subs = append(subs, sub)
			}
			c.mu.Unlock()
			for _, sub := range subs {
				select {
				case sub.ch <- env:
				default:
					// Drop if subscriber cannot keep up (e.g. high-rate RMS levels).
				}
			}
		}
	}
}

func fromRPCErr(rerr *rpcError) error {
	if rerr == nil {
		return nil
	}
	switch rerr.Data {
	case codeNotListening:
		return ErrNotListening
	case codeNotReady:
		return ErrNotReady
	case codeHistoryOff:
		return ErrHistoryOff
	case codeNotFound:
		return history.ErrNotFound
	case codeBusy:
		return ErrBusy
	case codeNoKeyring:
		return &wrapped{rerr.Message, ErrNoKeyring}
	case codeInUse:
		return &wrapped{rerr.Message, ErrProviderInUse}
	case codeNeedsConsent:
		return &wrapped{rerr.Message, ErrNeedsConsent}
	default:
		return errors.New(rerr.Message)
	}
}

func (c *UnixClient) call(method string, params any, out any) error {
	id := c.nextID.Add(1)
	rawID, _ := json.Marshal(id)
	var rawParams json.RawMessage
	if params != nil {
		b, err := json.Marshal(params)
		if err != nil {
			return err
		}
		rawParams = b
	}
	req := rpcRequest{JSONRPC: "2.0", ID: rawID, Method: method, Params: rawParams}
	data, err := json.Marshal(req)
	if err != nil {
		return err
	}
	data = append(data, '\n')

	ch := make(chan rpcEnvelope, 1)
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return ErrServiceDown
	}
	c.pending[id] = ch
	c.mu.Unlock()

	c.wmu.Lock()
	_, err = c.conn.Write(data)
	c.wmu.Unlock()
	if err != nil {
		c.mu.Lock()
		delete(c.pending, id)
		c.mu.Unlock()
		return fmt.Errorf("%w: %v", ErrServiceDown, err)
	}

	select {
	case env, ok := <-ch:
		if !ok {
			return ErrServiceDown
		}
		if env.Error != nil {
			return fromRPCErr(env.Error)
		}
		if out != nil && len(env.Result) > 0 {
			return json.Unmarshal(env.Result, out)
		}
		return nil
	case <-c.closeCh:
		return ErrServiceDown
	}
}

// Subscribe delivers server-push notifications to ev in order until the
// returned unsubscribe function is called.
func (c *UnixClient) Subscribe(ev ServiceEvents) (func(), error) {
	id := c.nextID.Add(1)
	sub := &subscriber{id: id, ch: make(chan rpcEnvelope, 128)}
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return nil, ErrServiceDown
	}
	c.subs[id] = sub
	c.mu.Unlock()

	done := make(chan struct{})
	go func() {
		for {
			select {
			case <-done:
				return
			case <-c.closeCh:
				return
			case env := <-sub.ch:
				dispatchEvent(env, ev)
			}
		}
	}()

	var once sync.Once
	return func() {
		once.Do(func() {
			c.mu.Lock()
			delete(c.subs, id)
			c.mu.Unlock()
			close(done)
		})
	}, nil
}

func dispatchEvent(env rpcEnvelope, ev ServiceEvents) {
	switch env.Method {
	case "event.StateChanged":
		if ev.StateChanged != nil {
			var p struct {
				State string `json:"state"`
			}
			if json.Unmarshal(env.Params, &p) == nil {
				ev.StateChanged(dictation.State(p.State))
			}
		}
	case "event.Level":
		if ev.Level != nil {
			var p struct {
				RMS float64 `json:"rms"`
			}
			if json.Unmarshal(env.Params, &p) == nil {
				ev.Level(p.RMS)
			}
		}
	case "event.LiveText":
		if ev.LiveText != nil {
			var p struct {
				Text string `json:"text"`
			}
			if json.Unmarshal(env.Params, &p) == nil {
				ev.LiveText(p.Text)
			}
		}
	case "event.DictationFinished":
		if ev.Finished != nil {
			var p struct {
				ID              uint64 `json:"id"`
				Text            string `json:"text"`
				InsertionMethod string `json:"insertionMethod"`
				LatencyMs       uint32 `json:"latencyMs"`
			}
			if json.Unmarshal(env.Params, &p) == nil {
				ev.Finished(dictation.Result{
					ID:              p.ID,
					Text:            p.Text,
					InsertionMethod: p.InsertionMethod,
					Timings:         dictation.Timings{ReleaseToText: time.Duration(p.LatencyMs) * time.Millisecond},
				})
			}
		}
	case "event.CloudChosen":
		if ev.CloudChosen != nil {
			var p struct {
				Speech  string `json:"speech"`
				Cleanup string `json:"cleanup"`
			}
			if json.Unmarshal(env.Params, &p) == nil {
				ev.CloudChosen(p.Speech, p.Cleanup)
			}
		}
	case "event.Error":
		if ev.Error != nil {
			var p struct {
				Code    string `json:"code"`
				Message string `json:"message"`
			}
			if json.Unmarshal(env.Params, &p) == nil {
				ev.Error(p.Code, p.Message)
			}
		}
	case "event.ModelChanged":
		if ev.ModelChanged != nil {
			var p struct {
				ID string `json:"id"`
			}
			if json.Unmarshal(env.Params, &p) == nil {
				ev.ModelChanged(p.ID)
			}
		}
	case "event.ConfigChanged":
		if ev.ConfigChanged != nil {
			ev.ConfigChanged()
		}
	case "event.StyleChosen":
		if ev.StyleChosen != nil {
			var p struct {
				Name string `json:"name"`
			}
			if json.Unmarshal(env.Params, &p) == nil {
				ev.StyleChosen(p.Name)
			}
		}
	case "event.ProvidersChanged":
		if ev.ProvidersChanged != nil {
			ev.ProvidersChanged()
		}
	}
}

// Core methods.

func (c *UnixClient) Start(mode string) error {
	return c.call("Start", map[string]string{"mode": mode}, nil)
}

func (c *UnixClient) Stop() error       { return c.call("Stop", nil, nil) }
func (c *UnixClient) Cancel() error     { return c.call("Cancel", nil, nil) }
func (c *UnixClient) HotkeyDown() error { return c.call("HotkeyDown", nil, nil) }
func (c *UnixClient) HotkeyUp() error   { return c.call("HotkeyUp", nil, nil) }

func (c *UnixClient) SetPaused(on bool) error {
	return c.call("SetPaused", map[string]bool{"on": on}, nil)
}

func (c *UnixClient) Sounds() (bool, error) {
	var res struct {
		On bool `json:"on"`
	}
	err := c.call("GetSounds", nil, &res)
	return res.On, err
}

func (c *UnixClient) LiveTextInApp() (bool, error) {
	var res struct {
		On bool `json:"on"`
	}
	err := c.call("GetLiveTextInApp", nil, &res)
	return res.On, err
}

func (c *UnixClient) CleanupStatus() (string, error) {
	var res struct {
		Status string `json:"status"`
	}
	err := c.call("GetCleanupStatus", nil, &res)
	return res.Status, err
}

func (c *UnixClient) State() (dictation.State, error) {
	var res struct {
		State string `json:"state"`
	}
	err := c.call("GetState", nil, &res)
	return dictation.State(res.State), err
}

func (c *UnixClient) Stats() (Stats, error) {
	var w wireStats
	if err := c.call("GetStats", nil, &w); err != nil {
		return Stats{}, err
	}
	st := Stats{RSS: w.RSS, Model: w.Model}
	for _, m := range w.Latencies {
		st.Latencies = append(st.Latencies, time.Duration(m)*time.Millisecond)
	}
	return st, nil
}

func (c *UnixClient) Shutdown() error { return c.call("Shutdown", nil, nil) }

func (c *UnixClient) ReloadConfig() error { return c.call("ReloadConfig", nil, nil) }

// History methods.

func (c *UnixClient) History(limit int) ([]history.Entry, error) {
	var ws []wireEntry
	if err := c.call("ListHistory", map[string]int{"limit": limit}, &ws); err != nil {
		return nil, err
	}
	es := make([]history.Entry, len(ws))
	for i, w := range ws {
		es[i] = fromWireEntry(w)
	}
	return es, nil
}

func (c *UnixClient) SearchHistory(query string, limit int) ([]history.Entry, error) {
	var ws []wireEntry
	if err := c.call("SearchHistory", map[string]any{"query": query, "limit": limit}, &ws); err != nil {
		return nil, err
	}
	es := make([]history.Entry, len(ws))
	for i, w := range ws {
		es[i] = fromWireEntry(w)
	}
	return es, nil
}

func (c *UnixClient) GetHistory(id int64) (history.Entry, error) {
	var w wireEntry
	if err := c.call("GetHistory", map[string]int64{"id": id}, &w); err != nil {
		return history.Entry{}, err
	}
	return fromWireEntry(w), nil
}

func (c *UnixClient) DeleteHistory(id int64) error {
	return c.call("DeleteHistory", map[string]int64{"id": id}, nil)
}

// Model & dictionary methods.

func (c *UnixClient) Models() ([]dictation.ModelInfo, error) {
	var ws []wireModel
	if err := c.call("ListModels", nil, &ws); err != nil {
		return nil, err
	}
	out := make([]dictation.ModelInfo, len(ws))
	for i, w := range ws {
		out[i] = dictation.ModelInfo(w)
	}
	return out, nil
}

func (c *UnixClient) UseModel(id string) error {
	return c.call("UseModel", map[string]string{"id": id}, nil)
}

func (c *UnixClient) ReloadDictionary() error {
	return c.call("ReloadDictionary", nil, nil)
}

// Provider methods.

func (c *UnixClient) Providers() ([]provider.Provider, error) {
	var ws []wireProvider
	if err := c.call("ListProviders", nil, &ws); err != nil {
		return nil, err
	}
	out := make([]provider.Provider, len(ws))
	for i, w := range ws {
		out[i] = provider.Provider{
			ID: w.ID, Name: w.Name, Preset: provider.PresetID(w.Preset),
			BaseURL: w.BaseURL, SpeechFormat: provider.SpeechFormat(w.SpeechFormat),
		}
	}
	return out, nil
}

func (c *UnixClient) ProviderPresets() ([]provider.Preset, error) {
	var ws []wirePreset
	if err := c.call("ListProviderPresets", nil, &ws); err != nil {
		return nil, err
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
		out[i] = provider.Preset{
			ID: provider.PresetID(w.ID), Name: w.Name, BaseURL: w.BaseURL,
			SpeechFormat: provider.SpeechFormat(w.SpeechFormat), Recommended: rec,
		}
	}
	return out, nil
}

func (c *UnixClient) AddProvider(preset provider.PresetID, name, baseURL, key string) (id, check string, err error) {
	var res struct {
		ID    string `json:"id"`
		Check string `json:"check"`
	}
	err = c.call("AddProvider", map[string]string{
		"preset": string(preset), "name": name, "baseUrl": baseURL, "key": key,
	}, &res)
	return res.ID, res.Check, err
}

func (c *UnixClient) ReplaceProviderKey(id, key string) (check string, err error) {
	var res struct {
		Check string `json:"check"`
	}
	err = c.call("ReplaceProviderKey", map[string]string{"id": id, "key": key}, &res)
	return res.Check, err
}

func (c *UnixClient) RemoveProvider(id string) error {
	return c.call("RemoveProvider", map[string]string{"id": id}, nil)
}

func (c *UnixClient) TestProvider(id string) (check string, err error) {
	var res struct {
		Check string `json:"check"`
	}
	err = c.call("TestProvider", map[string]string{"id": id}, &res)
	return res.Check, err
}

func (c *UnixClient) ProviderModels(id string, stage provider.Stage) ([]string, error) {
	var ms []string
	err := c.call("ListProviderModels", map[string]string{"id": id, "stage": string(stage)}, &ms)
	return ms, err
}

// Stage methods.

func (c *UnixClient) Stage(st provider.Stage) (StageInfo, error) {
	var w wireStage
	if err := c.call("GetStage", map[string]string{"stage": string(st)}, &w); err != nil {
		return StageInfo{}, err
	}
	return StageInfo{
		Stage:     config.Stage{Mode: config.Mode(w.Mode), Provider: w.Provider, Model: w.Model},
		Consented: w.Consented,
		Status:    w.Status,
	}, nil
}

func (c *UnixClient) SetStage(st provider.Stage, s config.Stage) error {
	return c.call("SetStage", map[string]string{
		"stage": string(st), "mode": string(s.Mode), "provider": s.Provider, "model": s.Model,
	}, nil)
}

func (c *UnixClient) GiveConsent(st provider.Stage, providerID string) error {
	return c.call("GiveConsent", map[string]string{"stage": string(st), "provider": providerID}, nil)
}

// Style methods.

func (c *UnixClient) TryStyle(styleJSON, transcript string) (text, verdict string, err error) {
	var res struct {
		Text    string `json:"text"`
		Verdict string `json:"verdict"`
	}
	err = c.call("TryStyle", map[string]string{"styleJson": styleJSON, "transcript": transcript}, &res)
	return res.Text, res.Verdict, err
}

