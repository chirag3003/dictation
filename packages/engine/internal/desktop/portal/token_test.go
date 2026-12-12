package portal

import (
	"path/filepath"
	"testing"
)

func TestTokenFileRoundTrip(t *testing.T) {
	f := TokenFile(filepath.Join(t.TempDir(), "sub", "token"))
	if got := f.Load(); got != "" {
		t.Fatalf("missing file gave %q", got)
	}
	if err := f.Save("abc"); err != nil {
		t.Fatal(err)
	}
	if got := f.Load(); got != "abc" {
		t.Fatalf("got %q", got)
	}
}

func TestRequestPath(t *testing.T) {
	got := requestPath(":1.42", "tok")
	if got != "/org/freedesktop/portal/desktop/request/1_42/tok" {
		t.Fatal(got)
	}
}
