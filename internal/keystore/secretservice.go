package keystore

import (
	"errors"
	"fmt"
	"time"

	"github.com/godbus/dbus/v5"
)

const (
	ssName       = "org.freedesktop.secrets"
	ssPath       = dbus.ObjectPath("/org/freedesktop/secrets")
	ssService    = "org.freedesktop.Secret.Service"
	ssCollection = "org.freedesktop.Secret.Collection"
	ssItem       = "org.freedesktop.Secret.Item"
	ssPrompt     = "org.freedesktop.Secret.Prompt"

	appAttr = "io.github.chirag3003.Dictation"
)

// promptTimeout bounds how long an unlock prompt may wait for the user.
var promptTimeout = 2 * time.Minute

// SecretService is a Store in the desktop keyring over the Secret Service
// D-Bus API. Each key is an item labelled "Dictation Provider key" with
// the attributes application=io.github.chirag3003.Dictation and
// provider=<ID>.
type SecretService struct {
	Conn *dbus.Conn // the session bus
}

// secret is the Secret Service's (oayays) secret struct.
type secret struct {
	Session     dbus.ObjectPath
	Parameters  []byte
	Value       []byte
	ContentType string
}

func attrs(id string) map[string]string {
	return map[string]string{"application": appAttr, "provider": id}
}

func (s SecretService) Save(id, key string) error {
	session, err := s.session()
	if err != nil {
		return fmt.Errorf("saving the key: %w", err)
	}
	defer s.closeSession(session)
	var coll dbus.ObjectPath
	if err := s.Conn.Object(ssName, ssPath).Call(ssService+".ReadAlias", 0, "default").Store(&coll); err != nil {
		return fmt.Errorf("saving the key: %w", unavailable(err))
	}
	if coll == "/" {
		return fmt.Errorf("saving the key: the keyring has no default collection: %w", ErrUnavailable)
	}
	if err := s.unlock([]dbus.ObjectPath{coll}); err != nil {
		return fmt.Errorf("saving the key: %w", err)
	}
	props := map[string]dbus.Variant{
		ssItem + ".Label":      dbus.MakeVariant("Dictation Provider key (" + id + ")"),
		ssItem + ".Attributes": dbus.MakeVariant(attrs(id)),
	}
	sec := secret{Session: session, Parameters: []byte{}, Value: []byte(key), ContentType: "text/plain"}
	var item, prompt dbus.ObjectPath
	if err := s.Conn.Object(ssName, coll).Call(ssCollection+".CreateItem", 0, props, sec, true).Store(&item, &prompt); err != nil {
		return fmt.Errorf("saving the key: %w", unavailable(err))
	}
	if _, err := s.prompt(prompt); err != nil {
		return fmt.Errorf("saving the key: %w", err)
	}
	return nil
}

func (s SecretService) Read(id string) (string, error) {
	items, err := s.search(id)
	if err != nil {
		return "", fmt.Errorf("reading the key: %w", err)
	}
	if len(items) == 0 {
		return "", ErrNotFound
	}
	session, err := s.session()
	if err != nil {
		return "", fmt.Errorf("reading the key: %w", err)
	}
	defer s.closeSession(session)
	var secrets map[dbus.ObjectPath]secret
	if err := s.Conn.Object(ssName, ssPath).Call(ssService+".GetSecrets", 0, items[:1], session).Store(&secrets); err != nil {
		return "", fmt.Errorf("reading the key: %w", unavailable(err))
	}
	sec, ok := secrets[items[0]]
	if !ok {
		return "", ErrNotFound
	}
	return string(sec.Value), nil
}

func (s SecretService) Delete(id string) error {
	items, err := s.search(id)
	if err != nil {
		return fmt.Errorf("deleting the key: %w", err)
	}
	for _, it := range items {
		var prompt dbus.ObjectPath
		if err := s.Conn.Object(ssName, it).Call(ssItem+".Delete", 0).Store(&prompt); err != nil {
			return fmt.Errorf("deleting the key: %w", unavailable(err))
		}
		if _, err := s.prompt(prompt); err != nil {
			return fmt.Errorf("deleting the key: %w", err)
		}
	}
	return nil
}

// search finds the Provider's items, unlocking locked ones.
func (s SecretService) search(id string) ([]dbus.ObjectPath, error) {
	var unlocked, locked []dbus.ObjectPath
	if err := s.Conn.Object(ssName, ssPath).Call(ssService+".SearchItems", 0, attrs(id)).Store(&unlocked, &locked); err != nil {
		return nil, unavailable(err)
	}
	if len(locked) > 0 {
		if err := s.unlock(locked); err != nil {
			return nil, err
		}
		unlocked = append(unlocked, locked...)
	}
	return unlocked, nil
}

func (s SecretService) unlock(paths []dbus.ObjectPath) error {
	var done []dbus.ObjectPath
	var prompt dbus.ObjectPath
	if err := s.Conn.Object(ssName, ssPath).Call(ssService+".Unlock", 0, paths).Store(&done, &prompt); err != nil {
		return unavailable(err)
	}
	dismissed, err := s.prompt(prompt)
	if err != nil {
		return err
	}
	if dismissed {
		return fmt.Errorf("the keyring stayed locked: %w", ErrUnavailable)
	}
	return nil
}

// prompt runs a Secret Service prompt ("/" means none is needed) and
// reports whether the user dismissed it.
func (s SecretService) prompt(p dbus.ObjectPath) (dismissed bool, err error) {
	if p == "/" || p == "" {
		return false, nil
	}
	rule := []dbus.MatchOption{dbus.WithMatchObjectPath(p), dbus.WithMatchInterface(ssPrompt), dbus.WithMatchMember("Completed")}
	if err := s.Conn.AddMatchSignal(rule...); err != nil {
		return false, unavailable(err)
	}
	defer s.Conn.RemoveMatchSignal(rule...)
	ch := make(chan *dbus.Signal, 4)
	s.Conn.Signal(ch)
	defer s.Conn.RemoveSignal(ch)
	if err := s.Conn.Object(ssName, p).Call(ssPrompt+".Prompt", 0, "").Err; err != nil {
		return false, unavailable(err)
	}
	timeout := time.After(promptTimeout)
	for {
		select {
		case sig := <-ch:
			if sig.Path == p && sig.Name == ssPrompt+".Completed" && len(sig.Body) > 0 {
				d, _ := sig.Body[0].(bool)
				return d, nil
			}
		case <-timeout:
			return false, fmt.Errorf("the keyring prompt was not answered: %w", ErrUnavailable)
		}
	}
}

func (s SecretService) session() (dbus.ObjectPath, error) {
	if s.Conn == nil {
		return "", ErrUnavailable
	}
	var out dbus.Variant
	var session dbus.ObjectPath
	if err := s.Conn.Object(ssName, ssPath).Call(ssService+".OpenSession", 0, "plain", dbus.MakeVariant("")).Store(&out, &session); err != nil {
		return "", unavailable(err)
	}
	return session, nil
}

func (s SecretService) closeSession(p dbus.ObjectPath) {
	s.Conn.Object(ssName, p).Call("org.freedesktop.Secret.Session.Close", 0)
}

// unavailable wraps a bus error: no Secret Service on the bus means no
// keyring.
func unavailable(err error) error {
	var derr dbus.Error
	if errors.As(err, &derr) && (derr.Name == "org.freedesktop.DBus.Error.ServiceUnknown" ||
		derr.Name == "org.freedesktop.DBus.Error.NameHasNoOwner") {
		return ErrUnavailable
	}
	return fmt.Errorf("%w (%v)", ErrUnavailable, err)
}
