package llmserver

import (
	"os"
	"path/filepath"
	"strings"
)

// OnACPower reports whether the machine runs on mains power, reading the
// power_supply sysfs class under root. A machine with no mains supply listed
// (a desktop) counts as AC.
func OnACPower(root string) bool {
	entries, err := os.ReadDir(root)
	if err != nil {
		return true
	}
	sawMains := false
	for _, e := range entries {
		typ := readTrim(filepath.Join(root, e.Name(), "type"))
		if typ != "Mains" && typ != "USB" {
			continue
		}
		online := readTrim(filepath.Join(root, e.Name(), "online"))
		if online == "" {
			continue
		}
		sawMains = true
		if online == "1" {
			return true
		}
	}
	return !sawMains
}

func readTrim(path string) string {
	b, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(b))
}
