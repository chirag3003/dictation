package keystore_test

import (
	"bufio"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/godbus/dbus/v5"

	"github.com/chirag3003/dictation/internal/keystore"
)

// The fake behaves as every Store must.
func TestFakeSavesReadsAndDeletes(t *testing.T) {
	var s keystore.Store = keystore.NewFake()
	if _, err := s.Read("p1"); !errors.Is(err, keystore.ErrNotFound) {
		t.Fatalf("Read of nothing = %v", err)
	}
	if err := s.Save("p1", "sk-1"); err != nil {
		t.Fatal(err)
	}
	if err := s.Save("p1", "sk-2"); err != nil {
		t.Fatal(err)
	}
	if k, err := s.Read("p1"); err != nil || k != "sk-2" {
		t.Fatalf("Read = %q, %v", k, err)
	}
	if err := s.Delete("p1"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Read("p1"); !errors.Is(err, keystore.ErrNotFound) {
		t.Fatalf("Read after Delete = %v", err)
	}
	if err := s.Delete("p1"); err != nil {
		t.Fatalf("Delete of nothing = %v", err)
	}
}

func TestFakeUnavailableRefusesToSave(t *testing.T) {
	f := keystore.NewFake()
	f.SetUnavailable(true)
	err := f.Save("p1", "sk")
	if !errors.Is(err, keystore.ErrUnavailable) || !strings.Contains(err.Error(), "keyring") {
		t.Fatalf("Save = %v", err)
	}
	if _, err := f.Read("p1"); !errors.Is(err, keystore.ErrUnavailable) {
		t.Fatalf("Read = %v", err)
	}
}

// A session bus without a Secret Service is "no keyring".
func TestSecretServiceWithoutAKeyring(t *testing.T) {
	// A bare config: no service activation, so no keyring can start.
	conf := filepath.Join(t.TempDir(), "bus.conf")
	os.WriteFile(conf, []byte(`<busconfig><type>session</type><listen>unix:tmpdir=/tmp</listen>
<policy context="default"><allow send_destination="*" eavesdrop="true"/><allow eavesdrop="true"/><allow own="*"/></policy></busconfig>`), 0o644)
	cmd := exec.Command("dbus-daemon", "--config-file="+conf, "--nofork", "--nopidfile", "--print-address=1")
	out, _ := cmd.StdoutPipe()
	if err := cmd.Start(); err != nil {
		t.Skipf("dbus-daemon unavailable: %v", err)
	}
	t.Cleanup(func() { cmd.Process.Kill(); cmd.Wait() })
	addr, _ := bufio.NewReader(out).ReadString('\n')
	conn, err := dbus.Connect(strings.TrimSpace(addr))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	s := keystore.SecretService{Conn: conn}
	if err := s.Save("p1", "sk"); !errors.Is(err, keystore.ErrUnavailable) {
		t.Fatalf("Save = %v, want ErrUnavailable", err)
	}
	if _, err := s.Read("p1"); !errors.Is(err, keystore.ErrUnavailable) {
		t.Fatalf("Read = %v, want ErrUnavailable", err)
	}
}

// TestSecretServiceRoundTrip uses the real desktop keyring; it runs only
// with DICTATION_KEYRING_TEST=1.
func TestSecretServiceRoundTrip(t *testing.T) {
	if os.Getenv("DICTATION_KEYRING_TEST") != "1" {
		t.Skip("set DICTATION_KEYRING_TEST=1 to use the desktop keyring")
	}
	conn, err := dbus.ConnectSessionBus()
	if err != nil {
		t.Fatal(err)
	}
	s := keystore.SecretService{Conn: conn}
	id := "keystore-test"
	t.Cleanup(func() { s.Delete(id) })
	if err := s.Save(id, "sk-1"); err != nil {
		t.Fatal(err)
	}
	if err := s.Save(id, "sk-2"); err != nil {
		t.Fatal(err)
	}
	if k, err := s.Read(id); err != nil || k != "sk-2" {
		t.Fatalf("Read = %q, %v", k, err)
	}
	if err := s.Delete(id); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Read(id); !errors.Is(err, keystore.ErrNotFound) {
		t.Fatalf("Read after Delete = %v", err)
	}
}
