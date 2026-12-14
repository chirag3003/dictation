package ipc

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/chirag3003/dictation/internal/config"
	"github.com/chirag3003/dictation/internal/dictation"
	"github.com/chirag3003/dictation/internal/history"
	"github.com/chirag3003/dictation/internal/keystore"
	"github.com/chirag3003/dictation/internal/provider"
)

const providerTimeout = 20 * time.Second

// Wire JSON-RPC 2.0 envelopes.
type rpcRequest struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
	Data    string `json:"data,omitempty"`
}

type rpcResponse struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Result  any             `json:"result,omitempty"`
	Error   *rpcError       `json:"error,omitempty"`
}

type rpcNotification struct {
	JSONRPC string `json:"jsonrpc"`
	Method  string `json:"method"`
	Params  any    `json:"params,omitempty"`
}

// Typed error data codes mapped back to sentinel errors by UnixClient.
const (
	codeFailed       = "failed"
	codeNotReady     = "not_ready"
	codeNotListening = "not_listening"
	codeHistoryOff   = "history_off"
	codeNotFound     = "not_found"
	codeBusy         = "busy"
	codeNoKeyring    = "no_keyring"
	codeInUse        = "in_use"
	codeNeedsConsent = "needs_consent"
)

type wireEntry struct {
	ID              int64  `json:"id"`
	TimeMs          int64  `json:"timeMs"`
	Text            string `json:"text"`
	Model           string `json:"model"`
	LatencyMs       uint32 `json:"latencyMs"`
	InsertionMethod string `json:"insertionMethod"`
	TargetApp       string `json:"targetApp"`
	Transcript      string `json:"transcript"`
	Style           string `json:"style"`
	SpeechCloud     string `json:"speechCloud"`
	CleanupCloud    string `json:"cleanupCloud"`
}

func toWireEntry(e history.Entry) wireEntry {
	return wireEntry{
		ID: e.ID, TimeMs: e.Time.UnixMilli(), Text: e.Text, Model: e.Model,
		LatencyMs: uint32(e.Latency / time.Millisecond), InsertionMethod: e.InsertionMethod,
		TargetApp: e.TargetApp, Transcript: e.Transcript, Style: e.Style,
		SpeechCloud: e.SpeechCloud, CleanupCloud: e.CleanupCloud,
	}
}

func fromWireEntry(w wireEntry) history.Entry {
	return history.Entry{
		ID: w.ID, Time: time.UnixMilli(w.TimeMs), Text: w.Text, Model: w.Model,
		Latency: time.Duration(w.LatencyMs) * time.Millisecond, InsertionMethod: w.InsertionMethod,
		TargetApp: w.TargetApp, Transcript: w.Transcript, Style: w.Style,
		SpeechCloud: w.SpeechCloud, CleanupCloud: w.CleanupCloud,
	}
}

type wireModel struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Installed bool   `json:"installed"`
	Streaming bool   `json:"streaming"`
	Selected  bool   `json:"selected"`
}

type wireProvider struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	Preset       string `json:"preset"`
	BaseURL      string `json:"baseUrl"`
	SpeechFormat string `json:"speechFormat"`
}

type wirePreset struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	BaseURL      string `json:"baseUrl"`
	SpeechFormat string `json:"speechFormat"`
	Speech       string `json:"speech"`
	Cleanup      string `json:"cleanup"`
}

type wireStats struct {
	RSS       int64    `json:"rss"`
	Model     string   `json:"model"`
	Latencies []uint32 `json:"latenciesMs"`
}

type wireStage struct {
	Mode      string   `json:"mode"`
	Provider  string   `json:"provider"`
	Model     string   `json:"model"`
	Consented []string `json:"consented"`
	Status    string   `json:"status"`
}

// UnixServer exposes the background service over a Unix domain socket using
// newline-delimited JSON-RPC 2.0.
type UnixServer struct {
	path     string
	listener net.Listener

	mu            sync.RWMutex
	backend       Backend
	rss           func() int64
	history       HistoryStore
	sounds        bool
	liveTextInApp bool
	cleanupStatus string
	models        ModelSwitcher
	reloadConfig  func() error
	tryStyle      StyleTrier
	providers     *provider.Registry
	stageConfig   string
	stageStatus   map[provider.Stage]string
	shutdown      func()

	connMu sync.Mutex
	conns  map[*clientConn]struct{}
	closed bool
}

type clientConn struct {
	conn net.Conn
	wmu  sync.Mutex
}

func (c *clientConn) writeJSON(v any) error {
	data, err := json.Marshal(v)
	if err != nil {
		return err
	}
	data = append(data, '\n')
	c.wmu.Lock()
	defer c.wmu.Unlock()
	_, err = c.conn.Write(data)
	return err
}

// NewUnixServer listens on socketPath. If another instance is already
// answering on socketPath, it returns an error; stale socket files are
// removed before binding.
func NewUnixServer(socketPath string) (*UnixServer, error) {
	if err := os.MkdirAll(filepath.Dir(socketPath), 0o700); err != nil {
		return nil, fmt.Errorf("ipc: create socket dir: %w", err)
	}
	if _, err := os.Stat(socketPath); err == nil {
		probe, dialErr := net.DialTimeout("unix", socketPath, 200*time.Millisecond)
		if dialErr == nil {
			_ = probe.Close()
			return nil, fmt.Errorf("ipc: background service is already running on %s", socketPath)
		}
		_ = os.Remove(socketPath)
	}
	ln, err := net.Listen("unix", socketPath)
	if err != nil {
		return nil, fmt.Errorf("ipc: listen unix %s: %w", socketPath, err)
	}
	s := &UnixServer{
		path:     socketPath,
		listener: ln,
		conns:    make(map[*clientConn]struct{}),
	}
	go s.acceptLoop()
	return s, nil
}

// Close stops accepting connections, closes all active clients, and removes
// the socket file.
func (s *UnixServer) Close() error {
	s.connMu.Lock()
	if s.closed {
		s.connMu.Unlock()
		return nil
	}
	s.closed = true
	for c := range s.conns {
		_ = c.conn.Close()
	}
	s.conns = make(map[*clientConn]struct{})
	s.connMu.Unlock()

	err := s.listener.Close()
	_ = os.Remove(s.path)
	return err
}

func (s *UnixServer) acceptLoop() {
	for {
		conn, err := s.listener.Accept()
		if err != nil {
			return
		}
		cc := &clientConn{conn: conn}
		s.connMu.Lock()
		if s.closed {
			s.connMu.Unlock()
			_ = conn.Close()
			return
		}
		s.conns[cc] = struct{}{}
		s.connMu.Unlock()
		go s.serveConn(cc)
	}
}

func (s *UnixServer) serveConn(cc *clientConn) {
	defer func() {
		s.connMu.Lock()
		delete(s.conns, cc)
		s.connMu.Unlock()
		_ = cc.conn.Close()
	}()

	sc := bufio.NewScanner(cc.conn)
	sc.Buffer(make([]byte, 64*1024), 4*1024*1024)
	for sc.Scan() {
		line := sc.Bytes()
		if len(line) == 0 {
			continue
		}
		var req rpcRequest
		if err := json.Unmarshal(line, &req); err != nil {
			continue
		}
		// Dispatch each request in a goroutine so long calls (e.g. AddProvider
		// or TryStyle) never block other calls or event delivery.
		go func(r rpcRequest) {
			res, rerr := s.dispatch(r.Method, r.Params)
			if len(r.ID) == 0 {
				return
			}
			resp := rpcResponse{JSONRPC: "2.0", ID: r.ID}
			if rerr != nil {
				resp.Error = rerr
			} else {
				if res == nil {
					res = map[string]any{}
				}
				resp.Result = res
			}
			_ = cc.writeJSON(resp)
		}(req)
	}
}

func (s *UnixServer) emit(name string, params any) {
	note := rpcNotification{
		JSONRPC: "2.0",
		Method:  "event." + name,
		Params:  params,
	}
	s.connMu.Lock()
	targets := make([]*clientConn, 0, len(s.conns))
	for c := range s.conns {
		targets = append(targets, c)
	}
	s.connMu.Unlock()
	for _, c := range targets {
		_ = c.writeJSON(note)
	}
}

// Serve starts answering method calls with b. rss reports resident memory.
func (s *UnixServer) Serve(b Backend, rss func() int64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.backend = b
	s.rss = rss
}

func (s *UnixServer) SetHistory(h HistoryStore) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.history = h
}

func (s *UnixServer) SetSounds(on bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.sounds = on
}

func (s *UnixServer) SetLiveTextInApp(on bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.liveTextInApp = on
}

func (s *UnixServer) SetCleanupStatus(st string) {
	s.mu.Lock()
	s.cleanupStatus = st
	s.mu.Unlock()
	s.SetStageStatus(provider.Cleanup, st)
}

func (s *UnixServer) SetModels(w ModelSwitcher) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.models = w
}

func (s *UnixServer) SetConfigReloader(reload func() error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.reloadConfig = reload
}

func (s *UnixServer) SetStyleTrier(f StyleTrier) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.tryStyle = f
}

func (s *UnixServer) SetProviders(r *provider.Registry) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.providers = r
}

func (s *UnixServer) SetStageConfig(path string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.stageConfig = path
}

func (s *UnixServer) SetStageStatus(st provider.Stage, status string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.stageStatus == nil {
		s.stageStatus = map[provider.Stage]string{}
	}
	s.stageStatus[st] = status
}

func (s *UnixServer) SetShutdown(fn func()) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.shutdown = fn
}

// StyleChosen broadcasts the active Style name for the Dictation in progress.
func (s *UnixServer) StyleChosen(name string) {
	s.emit("StyleChosen", map[string]string{"name": name})
}

// Events returns dictation.Events that broadcast over the socket.
func (s *UnixServer) Events() dictation.Events {
	return dictation.Events{
		StateChanged: func(st dictation.State) {
			s.emit("StateChanged", map[string]string{"state": string(st)})
		},
		Level: func(rms float64) {
			s.emit("Level", map[string]float64{"rms": rms})
		},
		LiveText: func(text string) {
			s.emit("LiveText", map[string]string{"text": text})
		},
		Finished: func(r dictation.Result) {
			s.emit("DictationFinished", map[string]any{
				"id":              r.ID,
				"text":            r.Text,
				"insertionMethod": r.InsertionMethod,
				"latencyMs":       uint32(r.Timings.ReleaseToText / time.Millisecond),
			})
		},
		CloudChosen: func(speech, cleanup string) {
			s.emit("CloudChosen", map[string]string{"speech": speech, "cleanup": cleanup})
		},
		Error: func(code, msg string) {
			s.emit("Error", map[string]string{"code": code, "message": msg})
		},
	}
}

func newRPCErr(data, msg string) *rpcError {
	return &rpcError{Code: -32000, Message: msg, Data: data}
}

func toRPCErr(err error) *rpcError {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, dictation.ErrNotListening):
		return newRPCErr(codeNotListening, err.Error())
	default:
		return newRPCErr(codeFailed, err.Error())
	}
}

func (s *UnixServer) getBackend() (Backend, *rpcError) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.backend == nil {
		return nil, newRPCErr(codeNotReady, "service is still loading")
	}
	return s.backend, nil
}

func (s *UnixServer) getHistory() (HistoryStore, *rpcError) {
	if _, err := s.getBackend(); err != nil {
		return nil, err
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.history == nil {
		return nil, newRPCErr(codeHistoryOff, ErrHistoryOff.Error())
	}
	return s.history, nil
}

func (s *UnixServer) getSwitcher() (ModelSwitcher, *rpcError) {
	if _, err := s.getBackend(); err != nil {
		return nil, err
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.models == nil {
		return nil, newRPCErr(codeNotReady, "model switching is unavailable")
	}
	return s.models, nil
}

func (s *UnixServer) getRegistry() (*provider.Registry, *rpcError) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.providers == nil {
		return nil, newRPCErr(codeNotReady, "Providers are unavailable")
	}
	return s.providers, nil
}

func (s *UnixServer) getStagePath(stage string) (string, provider.Stage, *rpcError) {
	st := provider.Stage(stage)
	if st != provider.Speech && st != provider.Cleanup {
		return "", "", newRPCErr(codeFailed, fmt.Sprintf("unknown stage %q", stage))
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.stageConfig == "" {
		return "", "", newRPCErr(codeNotReady, "stage settings are unavailable")
	}
	return s.stageConfig, st, nil
}

func historyRPCErr(err error) *rpcError {
	if errors.Is(err, history.ErrNotFound) {
		return newRPCErr(codeNotFound, err.Error())
	}
	return toRPCErr(err)
}

func providerRPCErr(err error) *rpcError {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, keystore.ErrUnavailable):
		return newRPCErr(codeNoKeyring, err.Error())
	case errors.Is(err, provider.ErrInUse):
		return newRPCErr(codeInUse, err.Error())
	}
	return toRPCErr(err)
}

func errText(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

func whatIsSent(st provider.Stage) string {
	if st == provider.Speech {
		return "your audio"
	}
	return "your Transcript text"
}

func selectedModel(w ModelSwitcher) string {
	for _, i := range w.Models() {
		if i.Selected {
			return i.ID
		}
	}
	return ""
}

func (s *UnixServer) dispatch(method string, raw json.RawMessage) (any, *rpcError) {
	switch method {
	case "Start":
		b, rerr := s.getBackend()
		if rerr != nil {
			return nil, rerr
		}
		var p struct {
			Mode string `json:"mode"`
		}
		if err := json.Unmarshal(raw, &p); err != nil {
			return nil, newRPCErr(codeFailed, err.Error())
		}
		switch p.Mode {
		case ModeHold:
			return nil, toRPCErr(b.Start(true))
		case ModeListen:
			return nil, toRPCErr(b.Start(false))
		default:
			return nil, newRPCErr(codeFailed, fmt.Sprintf("unknown mode %q", p.Mode))
		}

	case "Stop":
		b, rerr := s.getBackend()
		if rerr != nil {
			return nil, rerr
		}
		return nil, toRPCErr(b.Stop())

	case "Cancel":
		b, rerr := s.getBackend()
		if rerr != nil {
			return nil, rerr
		}
		b.Cancel()
		return nil, nil

	case "HotkeyDown":
		b, rerr := s.getBackend()
		if rerr != nil {
			return nil, rerr
		}
		err := b.HotkeyDown()
		if errors.Is(err, dictation.ErrNotListening) {
			return nil, nil
		}
		return nil, toRPCErr(err)

	case "HotkeyUp":
		b, rerr := s.getBackend()
		if rerr != nil {
			return nil, rerr
		}
		err := b.HotkeyUp()
		if errors.Is(err, dictation.ErrNotListening) {
			return nil, nil
		}
		return nil, toRPCErr(err)

	case "SetPaused":
		b, rerr := s.getBackend()
		if rerr != nil {
			return nil, rerr
		}
		var p struct {
			On bool `json:"on"`
		}
		if err := json.Unmarshal(raw, &p); err != nil {
			return nil, newRPCErr(codeFailed, err.Error())
		}
		b.SetPaused(p.On)
		return nil, nil

	case "GetSounds":
		s.mu.RLock()
		on := s.sounds
		s.mu.RUnlock()
		return map[string]bool{"on": on}, nil

	case "GetLiveTextInApp":
		s.mu.RLock()
		on := s.liveTextInApp
		s.mu.RUnlock()
		return map[string]bool{"on": on}, nil

	case "GetCleanupStatus":
		s.mu.RLock()
		st := s.cleanupStatus
		s.mu.RUnlock()
		return map[string]string{"status": st}, nil

	case "GetState":
		b, rerr := s.getBackend()
		if rerr != nil {
			return nil, rerr
		}
		return map[string]string{"state": string(b.State())}, nil

	case "GetStats":
		b, rerr := s.getBackend()
		if rerr != nil {
			return nil, rerr
		}
		s.mu.RLock()
		rssFn := s.rss
		s.mu.RUnlock()
		var rss int64
		if rssFn != nil {
			rss = rssFn()
		}
		lats := b.RecentLatencies()
		ms := make([]uint32, len(lats))
		for i, d := range lats {
			ms[i] = uint32(d / time.Millisecond)
		}
		return wireStats{RSS: rss, Model: b.Model(), Latencies: ms}, nil

	case "Shutdown":
		s.mu.RLock()
		fn := s.shutdown
		s.mu.RUnlock()
		if fn != nil {
			go fn()
		}
		return nil, nil

	case "ReloadConfig":
		if _, rerr := s.getBackend(); rerr != nil {
			return nil, rerr
		}
		s.mu.RLock()
		reload := s.reloadConfig
		s.mu.RUnlock()
		if reload == nil {
			return nil, newRPCErr(codeNotReady, "config reloading is unavailable")
		}
		err := reload()
		s.emit("ConfigChanged", map[string]any{})
		return nil, toRPCErr(err)

	case "ListHistory":
		h, rerr := s.getHistory()
		if rerr != nil {
			return nil, rerr
		}
		var p struct {
			Limit int `json:"limit"`
		}
		_ = json.Unmarshal(raw, &p)
		es, err := h.List(p.Limit)
		if err != nil {
			return nil, historyRPCErr(err)
		}
		out := make([]wireEntry, len(es))
		for i, e := range es {
			out[i] = toWireEntry(e)
		}
		return out, nil

	case "SearchHistory":
		h, rerr := s.getHistory()
		if rerr != nil {
			return nil, rerr
		}
		var p struct {
			Query string `json:"query"`
			Limit int    `json:"limit"`
		}
		if err := json.Unmarshal(raw, &p); err != nil {
			return nil, newRPCErr(codeFailed, err.Error())
		}
		es, err := h.Search(p.Query, p.Limit)
		if err != nil {
			return nil, historyRPCErr(err)
		}
		out := make([]wireEntry, len(es))
		for i, e := range es {
			out[i] = toWireEntry(e)
		}
		return out, nil

	case "GetHistory":
		h, rerr := s.getHistory()
		if rerr != nil {
			return nil, rerr
		}
		var p struct {
			ID int64 `json:"id"`
		}
		if err := json.Unmarshal(raw, &p); err != nil {
			return nil, newRPCErr(codeFailed, err.Error())
		}
		e, err := h.Get(p.ID)
		if err != nil {
			return nil, historyRPCErr(err)
		}
		return toWireEntry(e), nil

	case "DeleteHistory":
		h, rerr := s.getHistory()
		if rerr != nil {
			return nil, rerr
		}
		var p struct {
			ID int64 `json:"id"`
		}
		if err := json.Unmarshal(raw, &p); err != nil {
			return nil, newRPCErr(codeFailed, err.Error())
		}
		return nil, historyRPCErr(h.Delete(p.ID))

	case "ListModels":
		w, rerr := s.getSwitcher()
		if rerr != nil {
			return nil, rerr
		}
		ms := w.Models()
		out := make([]wireModel, len(ms))
		for i, m := range ms {
			out[i] = wireModel(m)
		}
		return out, nil

	case "UseModel":
		w, rerr := s.getSwitcher()
		if rerr != nil {
			return nil, rerr
		}
		var p struct {
			ID string `json:"id"`
		}
		if err := json.Unmarshal(raw, &p); err != nil {
			return nil, newRPCErr(codeFailed, err.Error())
		}
		if err := w.Use(p.ID); err != nil {
			if selectedModel(w) == p.ID {
				s.emit("ModelChanged", map[string]string{"id": p.ID})
			}
			if errors.Is(err, dictation.ErrBusy) {
				return nil, newRPCErr(codeBusy, err.Error())
			}
			return nil, toRPCErr(err)
		}
		s.emit("ModelChanged", map[string]string{"id": p.ID})
		return nil, nil

	case "ReloadDictionary":
		w, rerr := s.getSwitcher()
		if rerr != nil {
			return nil, rerr
		}
		if err := w.Reload(); err != nil {
			if errors.Is(err, dictation.ErrBusy) {
				return nil, newRPCErr(codeBusy, err.Error())
			}
			return nil, toRPCErr(err)
		}
		return nil, nil

	case "ListProviders":
		r, rerr := s.getRegistry()
		if rerr != nil {
			return nil, rerr
		}
		ps, err := r.List()
		if err != nil {
			return nil, toRPCErr(err)
		}
		out := make([]wireProvider, len(ps))
		for i, p := range ps {
			out[i] = wireProvider{p.ID, p.Name, string(p.Preset), p.BaseURL, string(p.SpeechFormat)}
		}
		return out, nil

	case "ListProviderPresets":
		ps := provider.Presets()
		out := make([]wirePreset, len(ps))
		for i, p := range ps {
			out[i] = wirePreset{
				ID: string(p.ID), Name: p.Name, BaseURL: p.BaseURL,
				SpeechFormat: string(p.SpeechFormat),
				Speech:       p.Recommended[provider.Speech],
				Cleanup:      p.Recommended[provider.Cleanup],
			}
		}
		return out, nil

	case "AddProvider":
		r, rerr := s.getRegistry()
		if rerr != nil {
			return nil, rerr
		}
		var p struct {
			Preset  string `json:"preset"`
			Name    string `json:"name"`
			BaseURL string `json:"baseUrl"`
			Key     string `json:"key"`
		}
		if err := json.Unmarshal(raw, &p); err != nil {
			return nil, newRPCErr(codeFailed, err.Error())
		}
		ctx, cancel := context.WithTimeout(context.Background(), providerTimeout)
		defer cancel()
		prov, check, err := r.Add(ctx, provider.PresetID(p.Preset), p.Name, p.BaseURL, p.Key)
		if err != nil {
			return nil, providerRPCErr(err)
		}
		s.emit("ProvidersChanged", map[string]any{})
		return map[string]string{"id": prov.ID, "check": errText(check)}, nil

	case "ReplaceProviderKey":
		r, rerr := s.getRegistry()
		if rerr != nil {
			return nil, rerr
		}
		var p struct {
			ID  string `json:"id"`
			Key string `json:"key"`
		}
		if err := json.Unmarshal(raw, &p); err != nil {
			return nil, newRPCErr(codeFailed, err.Error())
		}
		ctx, cancel := context.WithTimeout(context.Background(), providerTimeout)
		defer cancel()
		check, err := r.ReplaceKey(ctx, p.ID, p.Key)
		if err != nil {
			return nil, providerRPCErr(err)
		}
		s.emit("ProvidersChanged", map[string]any{})
		return map[string]string{"check": errText(check)}, nil

	case "RemoveProvider":
		r, rerr := s.getRegistry()
		if rerr != nil {
			return nil, rerr
		}
		var p struct {
			ID string `json:"id"`
		}
		if err := json.Unmarshal(raw, &p); err != nil {
			return nil, newRPCErr(codeFailed, err.Error())
		}
		if err := r.Remove(p.ID); err != nil {
			return nil, providerRPCErr(err)
		}
		s.emit("ProvidersChanged", map[string]any{})
		return nil, nil

	case "TestProvider":
		r, rerr := s.getRegistry()
		if rerr != nil {
			return nil, rerr
		}
		var p struct {
			ID string `json:"id"`
		}
		if err := json.Unmarshal(raw, &p); err != nil {
			return nil, newRPCErr(codeFailed, err.Error())
		}
		ctx, cancel := context.WithTimeout(context.Background(), providerTimeout)
		defer cancel()
		err := r.Test(ctx, p.ID)
		if errors.Is(err, provider.ErrNotFound) || errors.Is(err, keystore.ErrUnavailable) {
			return nil, providerRPCErr(err)
		}
		return map[string]string{"check": errText(err)}, nil

	case "ListProviderModels":
		r, rerr := s.getRegistry()
		if rerr != nil {
			return nil, rerr
		}
		var p struct {
			ID    string `json:"id"`
			Stage string `json:"stage"`
		}
		if err := json.Unmarshal(raw, &p); err != nil {
			return nil, newRPCErr(codeFailed, err.Error())
		}
		ctx, cancel := context.WithTimeout(context.Background(), providerTimeout)
		defer cancel()
		ms, err := r.ListModels(ctx, p.ID, provider.Stage(p.Stage))
		if err != nil {
			return nil, providerRPCErr(err)
		}
		if ms == nil {
			ms = []string{}
		}
		return ms, nil

	case "GetStage":
		var p struct {
			Stage string `json:"stage"`
		}
		if err := json.Unmarshal(raw, &p); err != nil {
			return nil, newRPCErr(codeFailed, err.Error())
		}
		path, st, rerr := s.getStagePath(p.Stage)
		if rerr != nil {
			return nil, rerr
		}
		c, err := config.Load(path)
		if err != nil {
			return nil, toRPCErr(err)
		}
		consented := []string{}
		for _, prov := range c.Providers {
			if c.Consented(prov.ID, st) {
				consented = append(consented, prov.ID)
			}
		}
		eff := c.Effective(st)
		s.mu.RLock()
		status := s.stageStatus[st]
		s.mu.RUnlock()
		return wireStage{
			Mode: string(eff.Mode), Provider: eff.Provider, Model: eff.Model,
			Consented: consented, Status: status,
		}, nil

	case "SetStage":
		var p struct {
			Stage    string `json:"stage"`
			Mode     string `json:"mode"`
			Provider string `json:"provider"`
			Model    string `json:"model"`
		}
		if err := json.Unmarshal(raw, &p); err != nil {
			return nil, newRPCErr(codeFailed, err.Error())
		}
		path, st, rerr := s.getStagePath(p.Stage)
		if rerr != nil {
			return nil, rerr
		}
		stg := config.Stage{Mode: config.Mode(p.Mode), Provider: p.Provider, Model: p.Model}
		if stg.Mode == config.Cloud {
			r, rerr := s.getRegistry()
			if rerr != nil {
				return nil, rerr
			}
			prov, err := r.Get(p.Provider)
			if err != nil {
				return nil, providerRPCErr(err)
			}
			if _, err := r.Keys.Read(prov.ID); err != nil {
				return nil, toRPCErr(fmt.Errorf("%s has no key in the keyring; replace its key first", prov.Name))
			}
			c, err := config.Load(path)
			if err != nil {
				return nil, toRPCErr(err)
			}
			if !c.Consented(prov.ID, st) {
				return nil, newRPCErr(codeNeedsConsent, "agree to send "+whatIsSent(st)+" to "+prov.Name+" first")
			}
		}
		if err := config.SetStage(path, st, stg); err != nil {
			return nil, toRPCErr(err)
		}
		return s.dispatch("ReloadConfig", nil)

	case "GiveConsent":
		var p struct {
			Stage    string `json:"stage"`
			Provider string `json:"provider"`
		}
		if err := json.Unmarshal(raw, &p); err != nil {
			return nil, newRPCErr(codeFailed, err.Error())
		}
		path, st, rerr := s.getStagePath(p.Stage)
		if rerr != nil {
			return nil, rerr
		}
		if r, rerr := s.getRegistry(); rerr == nil {
			if _, err := r.Get(p.Provider); err != nil {
				return nil, providerRPCErr(err)
			}
		}
		return nil, toRPCErr(config.AddConsent(path, p.Provider, st))

	case "TryStyle":
		if _, rerr := s.getBackend(); rerr != nil {
			return nil, rerr
		}
		s.mu.RLock()
		f := s.tryStyle
		s.mu.RUnlock()
		if f == nil {
			return nil, newRPCErr(codeNotReady, "trying Styles is unavailable")
		}
		var p struct {
			StyleJSON  string `json:"styleJson"`
			Transcript string `json:"transcript"`
		}
		if err := json.Unmarshal(raw, &p); err != nil {
			return nil, newRPCErr(codeFailed, err.Error())
		}
		text, verdict, err := f(p.StyleJSON, p.Transcript)
		if err != nil {
			return nil, toRPCErr(err)
		}
		return map[string]string{"text": text, "verdict": verdict}, nil

	default:
		return nil, &rpcError{Code: -32601, Message: fmt.Sprintf("unknown method %q", method)}
	}
}

