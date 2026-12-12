package dbusapi

import "github.com/godbus/dbus/v5"

// StyleTrier runs a typed Transcript through a Style, given as the JSON of
// a style.Style, and returns the final text and the guard's verdict.
type StyleTrier func(styleJSON, transcript string) (text, verdict string, err error)

// SetStyleTrier sets what TryStyle runs; nil until set.
func (s *Server) SetStyleTrier(f StyleTrier) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.tryStyle = f
}

// StyleChosen tells the Overlay the Style of the Dictation in progress,
// "" for Default or none.
func (s *Server) StyleChosen(name string) { s.emit("StyleChosen", name) }

// TryStyle runs transcript through the Style styleJSON (the Hub's "Try it").
func (m methods) TryStyle(styleJSON, transcript string) (string, string, *dbus.Error) {
	if _, derr := m.backend(); derr != nil {
		return "", "", derr
	}
	m.s.mu.RLock()
	f := m.s.tryStyle
	m.s.mu.RUnlock()
	if f == nil {
		return "", "", dbus.NewError(errNotReady, []any{"trying Styles is unavailable"})
	}
	text, verdict, err := f(styleJSON, transcript)
	if err != nil {
		return "", "", toDBus(err)
	}
	return text, verdict, nil
}

// TryStyle runs a typed Transcript through a Style (JSON of a style.Style)
// with the running Cleanup LLM.
func (c *Client) TryStyle(styleJSON, transcript string) (text, verdict string, err error) {
	err = c.call("TryStyle", styleJSON, transcript).Store(&text, &verdict)
	return text, verdict, fromDBus(err)
}
