package dbusapi

import "github.com/godbus/dbus/v5"

// SetConfigReloader sets what ReloadConfig runs: it reads the config file
// again and applies the changed settings without a restart.
func (s *Server) SetConfigReloader(reload func() error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.reloadConfig = reload
}

// ReloadConfig applies a changed config file without restarting the
// service. It emits ConfigChanged on success.
func (m methods) ReloadConfig() *dbus.Error {
	if _, derr := m.backend(); derr != nil {
		return derr
	}
	m.s.mu.RLock()
	reload := m.s.reloadConfig
	m.s.mu.RUnlock()
	if reload == nil {
		return dbus.NewError(errNotReady, []any{"config reloading is unavailable"})
	}
	if err := reload(); err != nil {
		return toDBus(err)
	}
	m.s.emit("ConfigChanged")
	return nil
}

// ReloadConfig makes the service apply the config file.
func (c *Client) ReloadConfig() error {
	return fromDBus(c.call("ReloadConfig").Err)
}
