package hub

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"

	"github.com/chirag3003/dictation/internal/config"
	"github.com/chirag3003/dictation/internal/style"
)

// StyleService is the part of the background service the Styles screen
// uses: in practice a *dbusapi.Client.
type StyleService interface {
	ReloadConfig() error
	TryStyle(styleJSON, transcript string) (text, verdict string, err error)
}

// StyleView is a Style as the Styles screen sees it.
type StyleView struct {
	style.Style
	Builtin  bool     `json:"builtin"`
	Modified bool     `json:"modified"` // a built-in that differs from its shipped version
	Warnings []string `json:"warnings"`
}

// StylesPage is the Styles screen.
type StylesPage struct {
	Styles []StyleView `json:"styles"`
	// Active is false with rules-only Cleanup, when Styles are ignored.
	Active bool `json:"active"`
}

// TryResult is the outcome of "Try it".
type TryResult struct {
	Text    string `json:"text"`
	Verdict string `json:"verdict"` // the divergence guard's verdict
}

// Styles backs the Styles screen. It writes styles.toml and asks the
// service to apply it.
type Styles struct {
	path, configPath string
	svc              StyleService
}

// NewStyles returns Styles over the file at path; svc may be nil.
func NewStyles(path, configPath string, svc StyleService) *Styles {
	return &Styles{path: path, configPath: configPath, svc: svc}
}

func (s *Styles) load() ([]style.Style, config.Config, error) {
	c, err := config.Load(s.configPath)
	if err != nil {
		return nil, c, err
	}
	ss, err := style.Load(s.path, style.Legacy{Formatting: c.Formatting, Rewrites: c.CleanupRewrites})
	return ss, c, err
}

// List returns the Styles in priority order.
func (s *Styles) List() (StylesPage, error) {
	ss, c, err := s.load()
	if err != nil {
		return StylesPage{}, err
	}
	p := StylesPage{Active: c.CleanupLLM, Styles: []StyleView{}}
	for _, st := range ss {
		v := StyleView{Style: st, Warnings: st.Warnings()}
		if v.Matches == nil {
			v.Matches = []style.Match{}
		}
		if v.Examples == nil {
			v.Examples = []style.Example{}
		}
		if v.Warnings == nil {
			v.Warnings = []string{}
		}
		if b, ok := style.Builtin(st.ID); ok {
			v.Builtin = true
			v.Modified = !reflect.DeepEqual(normal(b), normal(st))
		}
		p.Styles = append(p.Styles, v)
	}
	return p, nil
}

// normal drops empty slices, so nil and empty compare equal.
func normal(s style.Style) style.Style {
	if len(s.Matches) == 0 {
		s.Matches = nil
	}
	if len(s.Examples) == 0 {
		s.Examples = nil
	}
	return s
}

// Save replaces every Style, in the given order, and applies them.
func (s *Styles) Save(ss []style.Style) (Result, error) {
	seen := map[string]bool{}
	hasDefault := false
	for i := range ss {
		st := &ss[i]
		st.Name = strings.TrimSpace(st.Name)
		if st.Name == "" {
			return Result{}, errors.New("every Style needs a name")
		}
		if st.ID == "" || seen[st.ID] {
			return Result{}, fmt.Errorf("Style %q has a missing or duplicate id", st.Name)
		}
		seen[st.ID] = true
		hasDefault = hasDefault || st.ID == style.DefaultID
		st.Matches = clean(st.Matches, func(m style.Match) bool { return strings.TrimSpace(m.App) != "" })
		st.Examples = clean(st.Examples, func(e style.Example) bool {
			return strings.TrimSpace(e.Spoken) != "" && strings.TrimSpace(e.Expected) != ""
		})
	}
	if !hasDefault {
		return Result{}, errors.New("the Default Style can't be removed")
	}
	if err := style.Save(s.path, ss); err != nil {
		return Result{}, err
	}
	return s.apply()
}

func clean[T any](xs []T, keep func(T) bool) []T {
	var out []T
	for _, x := range xs {
		if keep(x) {
			out = append(out, x)
		}
	}
	return out
}

// Add appends a new, empty Style before Default and returns its id.
func (s *Styles) Add(name string) (string, error) {
	ss, _, err := s.load()
	if err != nil {
		return "", err
	}
	ids := map[string]bool{}
	for _, st := range ss {
		ids[st.ID] = true
	}
	id := ""
	for n := 1; id == "" || ids[id]; n++ {
		id = fmt.Sprintf("custom-%d", n)
	}
	if strings.TrimSpace(name) == "" {
		name = "New Style"
	}
	at := len(ss)
	for i, st := range ss {
		if st.ID == style.DefaultID {
			at = i
		}
	}
	ss = append(ss[:at], append([]style.Style{{ID: id, Name: name}}, ss[at:]...)...)
	if _, err := s.Save(ss); err != nil {
		return "", err
	}
	return id, nil
}

// Delete removes a Style the user added. Built-ins can only be reset.
func (s *Styles) Delete(id string) (Result, error) {
	if style.IsBuiltin(id) {
		return Result{}, errors.New("built-in Styles can be reset but not deleted")
	}
	ss, _, err := s.load()
	if err != nil {
		return Result{}, err
	}
	return s.Save(clean(ss, func(st style.Style) bool { return st.ID != id }))
}

// Reset restores a built-in Style to its shipped version.
func (s *Styles) Reset(id string) (Result, error) {
	ss, _, err := s.load()
	if err != nil {
		return Result{}, err
	}
	if ss, err = style.Reset(ss, id); err != nil {
		return Result{}, err
	}
	return s.Save(ss)
}

// Try runs a typed Transcript through st with the service's Cleanup LLM.
func (s *Styles) Try(st style.Style, transcript string) (TryResult, error) {
	if s.svc == nil {
		return TryResult{}, errors.New("the service is not running")
	}
	b, err := json.Marshal(st)
	if err != nil {
		return TryResult{}, err
	}
	text, verdict, err := s.svc.TryStyle(string(b), transcript)
	if err != nil {
		if ss, ok := state(err); ok && ss == StateServiceDown {
			return TryResult{}, errors.New("the service is not running")
		}
		return TryResult{}, err
	}
	return TryResult{Text: text, Verdict: verdict}, nil
}

func (s *Styles) apply() (Result, error) {
	if s.svc == nil {
		return Result{Note: "Saved; it applies when the service starts"}, nil
	}
	err := s.svc.ReloadConfig()
	if st, ok := state(err); ok && (st == StateServiceDown || st == StateLoading) {
		return Result{Note: "Saved; it applies when the service starts"}, nil
	}
	if err != nil {
		return Result{}, err
	}
	return Result{Applied: true}, nil
}

// InstalledApp is an App for the Styles screen's picker.
type InstalledApp struct {
	ID      string `json:"id"` // desktop app id, without .desktop
	Name    string `json:"name"`
	WMClass string `json:"wmClass"`
}

// InstalledApps lists the desktop apps on this system, by name.
func InstalledApps() []InstalledApp {
	var dirs []string
	if d := os.Getenv("XDG_DATA_HOME"); d != "" {
		dirs = append(dirs, d)
	} else if h, err := os.UserHomeDir(); err == nil {
		dirs = append(dirs, filepath.Join(h, ".local/share"))
	}
	sys := os.Getenv("XDG_DATA_DIRS")
	if sys == "" {
		sys = "/usr/local/share:/usr/share"
	}
	dirs = append(dirs, filepath.SplitList(sys)...)
	seen := map[string]bool{}
	apps := []InstalledApp{}
	for _, d := range dirs {
		files, _ := filepath.Glob(filepath.Join(d, "applications", "*.desktop"))
		for _, f := range files {
			id := strings.TrimSuffix(filepath.Base(f), ".desktop")
			if seen[id] {
				continue
			}
			seen[id] = true
			if a, ok := readDesktop(f); ok {
				a.ID = id
				apps = append(apps, a)
			}
		}
	}
	sort.Slice(apps, func(i, j int) bool { return strings.ToLower(apps[i].Name) < strings.ToLower(apps[j].Name) })
	return apps
}

// readDesktop reads the name and WM class of a .desktop file's main
// entry; hidden entries are skipped.
func readDesktop(path string) (InstalledApp, bool) {
	f, err := os.Open(path)
	if err != nil {
		return InstalledApp{}, false
	}
	defer f.Close()
	var a InstalledApp
	inEntry := false
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		l := strings.TrimSpace(sc.Text())
		if strings.HasPrefix(l, "[") {
			inEntry = l == "[Desktop Entry]"
			continue
		}
		k, v, ok := strings.Cut(l, "=")
		if !inEntry || !ok {
			continue
		}
		switch strings.TrimSpace(k) {
		case "Name":
			a.Name = strings.TrimSpace(v)
		case "StartupWMClass":
			a.WMClass = strings.TrimSpace(v)
		case "NoDisplay", "Hidden":
			if strings.TrimSpace(v) == "true" {
				return InstalledApp{}, false
			}
		}
	}
	return a, a.Name != ""
}
