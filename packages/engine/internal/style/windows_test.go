package style_test

import (
	"testing"

	"github.com/chirag3003/dictation/internal/style"
)

func TestBuiltinsMatchWindowsApps(t *testing.T) {
	builtins := style.Builtins()
	cases := []struct {
		name string
		app  style.App
		want string
	}{
		{"Edge Gmail", style.App{ID: "msedge", Title: "Inbox - Gmail - Microsoft Edge"}, "email"},
		{"Chrome ChatGPT", style.App{ID: "chrome", Title: "ChatGPT - Google Chrome"}, "ai-assistant"},
		{"New Outlook", style.App{ID: "olk", Title: "Mail - Outlook"}, "email"},
		{"Windows Terminal Claude", style.App{ID: "WindowsTerminal", Title: "claude - PowerShell"}, "coding-agent"},
		{"VS Code Opencode", style.App{ID: "Code", Title: "opencode - Visual Studio Code"}, "coding-agent"},
		{"Windows Discord", style.App{ID: "Discord", Title: "#general - Discord"}, "chat"},
		{"Windows Obsidian", style.App{ID: "Obsidian", Title: "Notes - Obsidian"}, "notes"},
		{"Windows Todoist", style.App{ID: "Todoist", Title: "Today - Todoist"}, "tasks"},
		{"Unknown App falls back to default", style.App{ID: "notepad", Title: "Untitled - Notepad"}, style.DefaultID},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := style.Pick(builtins, tc.app)
			if got.ID != tc.want {
				t.Fatalf("Pick(%+v) = %q, want %q", tc.app, got.ID, tc.want)
			}
		})
	}
}

