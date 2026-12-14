package windesktop

import "testing"

type memRegStore struct {
	vals map[string]string
}

func (m *memRegStore) getString(path, name string) (string, bool, error) {
	v, ok := m.vals[path+"\\"+name]
	return v, ok, nil
}

func (m *memRegStore) setString(path, name, value string) error {
	m.vals[path+"\\"+name] = value
	return nil
}

func (m *memRegStore) deleteValue(path, name string) error {
	delete(m.vals, path+"\\"+name)
	return nil
}

func TestAutostartToggle(t *testing.T) {
	store := &memRegStore{vals: map[string]string{}}
	a := &Autostart{store: store}

	on, err := a.Enabled()
	if err != nil || on {
		t.Fatalf("initial Enabled = (%v, %v), want (false, nil)", on, err)
	}
	if err := a.SetEnabled(true, `C:\Users\me\AppData\Local\Dictation\dictation-desktop.exe`); err != nil {
		t.Fatalf("SetEnabled(true): %v", err)
	}
	on, err = a.Enabled()
	if err != nil || !on {
		t.Fatalf("Enabled after set = (%v, %v), want (true, nil)", on, err)
	}
	got := store.vals[autostartRegPath+"\\"+autostartValueName]
	want := `"C:\Users\me\AppData\Local\Dictation\dictation-desktop.exe" --background`
	if got != want {
		t.Fatalf("registry value = %q, want %q", got, want)
	}
	if err := a.SetEnabled(false, ""); err != nil {
		t.Fatalf("SetEnabled(false): %v", err)
	}
	on, err = a.Enabled()
	if err != nil || on {
		t.Fatalf("Enabled after disable = (%v, %v), want (false, nil)", on, err)
	}
}

