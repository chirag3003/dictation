package style

import (
	"os"
	"strings"
	"testing"
)

func TestPickPrefersAppAndTitleOverAppOnlyOverDefault(t *testing.T) {
	styles := []Style{
		{ID: "chat", Name: "Chat", Matches: []Match{{App: "firefox"}}},
		{ID: "social", Name: "Social", Matches: []Match{{App: "firefox", Title: "LinkedIn"}}},
		{ID: "default", Name: "Default"},
	}
	cases := []struct {
		app  App
		want string
	}{
		{App{ID: "firefox", Title: "Feed | linkedin - Mozilla Firefox"}, "social"},
		{App{ID: "firefox", Title: "Slack"}, "chat"},
		{App{WMClass: "Firefox", Title: "x"}, "chat"},
		{App{ID: "org.gnome.TextEditor"}, "default"},
		{App{}, "default"},
	}
	for _, c := range cases {
		if got := Pick(styles, c.app).ID; got != c.want {
			t.Errorf("Pick(%+v) = %s, want %s", c.app, got, c.want)
		}
	}
}

func TestPickBreaksTiesByListOrder(t *testing.T) {
	styles := []Style{
		{ID: "a", Matches: []Match{{App: "slack"}}},
		{ID: "b", Matches: []Match{{App: "slack"}}},
		{ID: "default"},
	}
	if got := Pick(styles, App{ID: "slack"}).ID; got != "a" {
		t.Errorf("got %s, want a", got)
	}
}

func TestPickWithoutDefaultFallsBackToBuiltinDefault(t *testing.T) {
	if got := Pick(nil, App{ID: "x"}).ID; got != DefaultID {
		t.Errorf("got %s", got)
	}
}

func TestLoadWithoutFileSeedsBuiltinsAndMigratesDefaultSwitches(t *testing.T) {
	path := t.TempDir() + "/styles.toml"
	ss, err := Load(path, Legacy{Formatting: true, Rewrites: true})
	if err != nil {
		t.Fatal(err)
	}
	if len(ss) != 5 {
		t.Fatalf("got %d styles, want the 5 built-ins", len(ss))
	}
	d := Default(ss)
	if !d.Formatting || !d.MayRewrite {
		t.Errorf("Default = %+v, want formatting and may rewrite from the old config", d)
	}
	if _, err := os.Stat(path); err != nil {
		t.Errorf("migration did not write styles.toml: %v", err)
	}
	// Once written, the old config no longer matters.
	ss, _ = Load(path, Legacy{})
	if d := Default(ss); !d.Formatting || !d.MayRewrite {
		t.Errorf("after reload Default = %+v", d)
	}
}

func TestSaveAndLoadRoundTripKeepsOrderAndEdits(t *testing.T) {
	path := t.TempDir() + "/styles.toml"
	in := []Style{
		{ID: "mine", Name: "Mine", Matches: []Match{{App: "code", Title: "README"}}, Instructions: "Be terse.",
			Examples: []Example{{Spoken: "a", Expected: "b"}}, MayRewrite: true},
		{ID: "default", Name: "Default", Formatting: true},
	}
	if err := Save(path, in); err != nil {
		t.Fatal(err)
	}
	out, err := Load(path, Legacy{})
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != 2 || out[0].ID != "mine" || out[0].Matches[0].Title != "README" ||
		out[0].Examples[0].Expected != "b" || !out[0].MayRewrite || !out[1].Formatting {
		t.Errorf("round trip = %+v", out)
	}
}

func TestLoadAddsAMissingDefault(t *testing.T) {
	path := t.TempDir() + "/styles.toml"
	os.WriteFile(path, []byte("[[style]]\nid = \"x\"\nname = \"X\"\n"), 0o644)
	ss, err := Load(path, Legacy{})
	if err != nil {
		t.Fatal(err)
	}
	if ss[len(ss)-1].ID != DefaultID {
		t.Errorf("styles = %+v, want Default added last", ss)
	}
}

func TestResetRestoresShippedVersionInPlace(t *testing.T) {
	ss := Builtins()
	ss[0], ss[1] = ss[1], ss[0] // user reordered
	ss[0].Instructions = "edited"
	ss[0].Name = "Renamed"
	id := ss[0].ID
	got, err := Reset(ss, id)
	if err != nil {
		t.Fatal(err)
	}
	want, _ := Builtin(id)
	if got[0].ID != id || got[0].Instructions != want.Instructions || got[0].Name != want.Name {
		t.Errorf("reset = %+v", got[0])
	}
	if _, err := Reset(append(ss, Style{ID: "custom"}), "custom"); err == nil {
		t.Error("resetting a user Style should fail")
	}
}

func TestResetDefaultKeepsMigratedSwitchesOff(t *testing.T) {
	ss := []Style{{ID: DefaultID, Name: "D", Instructions: "x", Formatting: true}}
	got, _ := Reset(ss, DefaultID)
	if got[0].Instructions != "" || got[0].Name != "Default" {
		t.Errorf("got %+v", got[0])
	}
}

func TestBuiltinsMatchWebAppsInZen(t *testing.T) {
	for title, want := range map[string]string{
		"Inbox (3) - Gmail — Zen Browser": "email",
		"Feed | LinkedIn — Zen Browser":   "social",
		"general - Slack — Zen Browser":   "chat",
	} {
		if got := Pick(Builtins(), App{ID: "app.zen_browser.zen", Title: title}).ID; got != want {
			t.Errorf("Pick(Zen, %q) = %s, want %s", title, got, want)
		}
	}
}

func TestLayoutGivesPostsShortParagraphsAndMessagesLongOnes(t *testing.T) {
	text := "Wispr Flow doesn't work on Linux, so I built my own dictation app. It runs fully offline on your own machine. " +
		"Now it picks a style for each app, so email reads like email and posts read like posts."
	social, _ := Builtin("social")
	if got := social.Layout(text); !strings.Contains(got, "\n\nNow it picks") {
		t.Errorf("social layout = %q, want a paragraph at \"Now\"", got)
	}
	email, _ := Builtin("email")
	if got := email.Layout(text); got != text {
		t.Errorf("email layout = %q, want 46 words left as one paragraph", got)
	}
	plain := Style{ShortParagraphs: true}
	if got := plain.Layout(text); got != text {
		t.Errorf("layout without Formatting = %q, want it unchanged", got)
	}
}
