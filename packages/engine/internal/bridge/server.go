package bridge

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"sync"
	"time"
)

// maxLine bounds one request line. The Hub's own calls are small; the
// bound keeps a runaway line from eating memory.
const maxLine = 1 << 20

// Server dispatches Hub API calls over a line-delimited JSON-RPC stream.
// It is used by cmd/dictation-hub-bridge over stdin/stdout.
type Server struct {
	reg *Registry
	log *log.Logger
	// probe reports the connection state the status card shows; it backs
	// WatchState. May be nil, in which case nothing is watched.
	probe func(context.Context) (string, string, error)
	// models lists the Speech and Cleanup models for WatchDownloads; nil
	// when the platform has none.
	models func() ([]downloadState, error)

	// mic is the mic test, nil without a microphone.
	mic *micTest
	// ctrl backs internal tray/lifecycle calls (service.setPaused,
	// service.shutdown) that are not part of the webview Hub contract.
	ctrl ServiceControlAPI

	mu  sync.Mutex
	out io.Writer
}

// New returns a Server with every Hub API method registered over the Go
// Hub logic in h. Logs go to logw (the sidecar's stderr).
func New(h Hub, logw io.Writer) *Server {
	s := &Server{reg: NewRegistry(), log: log.New(logw, "bridge: ", log.LstdFlags), ctrl: h.ServiceControl}
	if h.History != nil {
		s.probe = func(context.Context) (string, string, error) {
			p, err := h.History.List("")
			if err != nil {
				return "", "", err
			}
			return pageState(p), pageSignature(p), nil
		}
	}
	if h.Models != nil {
		s.models = func() ([]downloadState, error) { return downloads(h.Models) }
	}
	registerMethods(s.reg, h)
	var mt *micTest
	if h.Mic != nil {
		mt = &micTest{mic: h.Mic, emit: s.Emit, interval: micEvery}
		s.mic = mt
	}
	registerSettingsMethods(s.reg, h, mt)
	s.emitAfter(HistoryChanged{Type: "history.changed"}, "history.delete", "history.reinsert")
	s.emitAfter(SettingsChanged{Type: "settings.changed"}, "settings.set", "settings.setHotkey")
	return s
}

// emitAfter makes the named methods push event once they succeed, so the
// Hub's queries refetch. Methods that are not registered are skipped.
func (s *Server) emitAfter(event any, names ...string) {
	for _, name := range names {
		m, ok := s.reg.Lookup(name)
		if !ok {
			continue
		}
		inner := m.Handle
		m.Handle = func(ctx context.Context, params json.RawMessage) (any, error) {
			res, err := inner(ctx, params)
			if err == nil {
				s.Emit(event)
			}
			return res, err
		}
		s.reg.Add(m)
	}
}

// Registry returns the methods this server serves. The golden contract
// test and the e2e smoke test walk it.
func (s *Server) Registry() *Registry { return s.reg }

// Serve reads requests from in, one JSON-RPC message per line, and writes
// one response line per request to out. Requests without an id are
// notifications: they are carried out but get no response. Serve returns
// nil when in is exhausted, so the sidecar exits cleanly when the Hub
// closes its stdin (ADR 0008).
func (s *Server) Serve(ctx context.Context, in io.Reader, out io.Writer) error {
	s.mu.Lock()
	s.out = out
	s.mu.Unlock()
	if s.mic != nil {
		// Leaving, however it happens (stdin closed, cancelled), must
		// release the microphone (ADR 0008).
		defer s.mic.stop()
	}
	sc := bufio.NewScanner(in)
	sc.Buffer(make([]byte, 0, 64*1024), maxLine)
	for sc.Scan() {
		if err := ctx.Err(); err != nil {
			return err
		}
		resp, answer := s.handle(ctx, sc.Bytes())
		if !answer {
			continue
		}
		if err := s.write(response{
			JSONRPC: "2.0", ID: resp.ID, Result: resp.Result, Error: resp.Error,
		}); err != nil {
			return err
		}
	}
	if err := sc.Err(); err != nil {
		return fmt.Errorf("reading requests: %w", err)
	}
	s.log.Print("stdin closed, exiting")
	return nil
}

// handle dispatches one request line. answer is false for notifications
// and for lines too broken to answer to.
func (s *Server) handle(ctx context.Context, line []byte) (resp response, answer bool) {
	var req request
	if err := json.Unmarshal(line, &req); err != nil {
		return response{
			JSONRPC: "2.0", ID: json.RawMessage("null"),
			Error: &Error{Code: CodeParse, Message: "invalid JSON: " + err.Error()},
		}, true
	}
	if req.JSONRPC != "2.0" || req.Method == "" {
		return response{
			JSONRPC: "2.0", ID: json.RawMessage("null"),
			Error: &Error{Code: CodeRequest, Message: "not a JSON-RPC 2.0 request"},
		}, true
	}
	if res, err, handled := s.handleInternal(req.Method, req.Params); handled {
		if len(req.ID) == 0 {
			return response{}, false
		}
		if err != nil {
			return response{JSONRPC: "2.0", ID: req.ID, Error: &Error{Code: CodeInternal, Message: err.Error()}}, true
		}
		raw, _ := json.Marshal(res)
		return response{JSONRPC: "2.0", ID: req.ID, Result: raw}, true
	}
	m, ok := s.reg.Lookup(req.Method)
	if !ok {
		if len(req.ID) == 0 {
			return response{}, false // notification for an unknown method: no answer to give
		}
		return response{
			JSONRPC: "2.0", ID: req.ID,
			Error: &Error{Code: CodeMethod, Message: fmt.Sprintf("no method %q", req.Method)},
		}, true
	}
	result, err := m.Handle(ctx, req.Params)
	if len(req.ID) == 0 { // notification: carry it out, answer nothing
		if err != nil {
			s.log.Printf("%s (notification): %v", req.Method, err)
		}
		return response{}, false
	}
	if err != nil {
		rerr := &Error{Code: CodeInternal, Message: err.Error()}
		if e, ok := err.(*Error); ok {
			rerr = e
		}
		return response{JSONRPC: "2.0", ID: req.ID, Error: rerr}, true
	}
	raw, err := json.Marshal(result)
	if err != nil {
		return response{
			JSONRPC: "2.0", ID: req.ID,
			Error: &Error{Code: CodeInternal, Message: "encoding result: " + err.Error()},
		}, true
	}
	return response{JSONRPC: "2.0", ID: req.ID, Result: raw}, true
}

// Emit pushes one Hub event to the Hub as a notification, one line on
// stdout. Rust forwards it to the frontend's events channel.
func (s *Server) Emit(event any) {
	params, err := json.Marshal(event)
	if err != nil {
		s.log.Printf("encoding event: %v", err)
		return
	}
	if err := s.write(notification{JSONRPC: "2.0", Method: EventMethod, Params: params}); err != nil {
		s.log.Printf("emitting event: %v", err)
	}
}

// WatchState probes the connection state every interval and emits an
// engine.status event whenever it changes. The first probe always emits,
// so a restarted sidecar re-syncs the Hub. It also emits history.changed
// when the history differs from the previous probe (never for the first). It returns when ctx is done.
func (s *Server) WatchState(ctx context.Context, interval time.Duration) {
	if s.probe == nil {
		return
	}
	last, lastSig := "", ""
	for {
		state, sig, err := s.probe(ctx)
		if err != nil {
			s.log.Printf("probing service state: %v", err)
			state = "" // forget the last state; re-emit when it comes back
		} else if state == "connected" {
			if lastSig != "" && sig != lastSig {
				s.Emit(HistoryChanged{Type: "history.changed"})
			}
			lastSig = sig
		}
		if state != last {
			last = state
			if state != "" {
				s.Emit(EngineStatus{Type: "engine.status", Connection: state})
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(interval):
		}
	}
}

// write marshals one message as a line on the shared stdout.
func (s *Server) write(msg any) error {
	line, err := json.Marshal(msg)
	if err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.out == nil {
		return nil // nothing to write to yet: the Hub is not reading
	}
	if _, err := s.out.Write(append(line, '\n')); err != nil {
		return err
	}
	if f, ok := s.out.(*bufio.Writer); ok {
		return f.Flush()
	}
	return nil
}
