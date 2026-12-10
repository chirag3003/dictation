package style

// zen is the Zen browser's App ID.
const zen = "app.zen_browser.zen"

// builtins are the shipped Styles, in their default list order. Reset
// restores one of these.
var builtins = []Style{
	{
		ID: "email", Name: "Email",
		Matches: []Match{
			{App: "org.gnome.Evolution"}, {App: "thunderbird"}, {App: "org.mozilla.Thunderbird"}, {App: "geary"},
			{App: "firefox", Title: "Gmail"}, {App: "firefox", Title: "Outlook"},
			{App: "google-chrome", Title: "Gmail"}, {App: "google-chrome", Title: "Outlook"},
			{App: zen, Title: "Gmail"}, {App: zen, Title: "Outlook"},
		},
		Instructions: "The text is an email. Use complete sentences and a clear, polite tone. Split a long message into paragraphs with a blank line between them. If the speaker dictates a greeting or sign-off, put it on its own line.",
		Examples: []Example{
			{Spoken: "Hi Sam. Thanks for the update I'll review the draft tomorrow and send notes. Best, Priya.", Expected: "Hi Sam,\n\nThanks for the update. I'll review the draft tomorrow and send notes.\n\nBest,\nPriya"},
		},
		Formatting: true,
	},
	{
		ID: "chat", Name: "Chat",
		Matches: []Match{
			{App: "slack"}, {App: "com.slack.Slack"}, {App: "discord"}, {App: "com.discordapp.Discord"},
			{App: "firefox", Title: "Slack"}, {App: "firefox", Title: "Discord"},
			{App: "google-chrome", Title: "Slack"}, {App: "google-chrome", Title: "Discord"},
			{App: zen, Title: "Slack"}, {App: zen, Title: "Discord"},
		},
		Instructions: "The text is a chat message. Keep it casual and short, as the speaker said it. Do not end the last sentence with a period; keep question and exclamation marks.",
		Examples: []Example{
			{Spoken: "Sounds good I'll be there in 5 minutes.", Expected: "Sounds good, I'll be there in 5 minutes"},
		},
	},
	{
		ID: "coding-agent", Name: "Coding agent",
		Matches:      []Match{{App: "org.gnome.Ptyxis", Title: "claude"}, {App: "org.gnome.Ptyxis", Title: "opencode"}, {App: "org.gnome.Terminal", Title: "claude"}, {App: "org.gnome.Terminal", Title: "opencode"}},
		Instructions: "The text is a prompt for a coding agent. Be precise. Keep identifiers, file paths, commands, flags and version numbers exactly as spoken, joining spoken symbols (dot, slash, dash, underscore) into them. No markdown, headings or bullet points.",
		Examples: []Example{
			{Spoken: "Run go test in the internal slash style package and fix what fails.", Expected: "Run go test in the internal/style package and fix what fails."},
		},
	},
	{
		ID: "social", Name: "Social post",
		Matches: []Match{
			{App: "firefox", Title: "LinkedIn"}, {App: "firefox", Title: " / X"},
			{App: "google-chrome", Title: "LinkedIn"}, {App: "google-chrome", Title: " / X"},
			{App: zen, Title: "LinkedIn"}, {App: zen, Title: " / X"},
		},
		Instructions: "The text is a social media post, such as on LinkedIn or X. Use short paragraphs separated by a blank line. Never add hooks, hashtags, emoji or calls to action the speaker did not say.",
		Examples: []Example{
			{Spoken: "So I finally shipped the app I've been building it lets you dictate on Linux completely offline. Now it also picks a style for each app. Would love your feedback.", Expected: "I finally shipped the app I've been building. It lets you dictate on Linux, completely offline.\n\nNow it also picks a style for each app.\n\nWould love your feedback."},
		},
		Formatting:      true,
		MayRewrite:      true,
		ShortParagraphs: true,
	},
	{
		ID: DefaultID, Name: "Default",
	},
}

// Builtins returns the shipped Styles in their default order, Default last.
func Builtins() []Style {
	out := make([]Style, len(builtins))
	for i, s := range builtins {
		out[i] = clone(s)
	}
	return out
}

// Builtin returns the shipped version of the Style with id.
func Builtin(id string) (Style, bool) {
	for _, s := range builtins {
		if s.ID == id {
			return clone(s), true
		}
	}
	return Style{}, false
}

// IsBuiltin reports whether id names a shipped Style.
func IsBuiltin(id string) bool {
	_, ok := Builtin(id)
	return ok
}

func clone(s Style) Style {
	s.Matches = append([]Match(nil), s.Matches...)
	s.Examples = append([]Example(nil), s.Examples...)
	return s
}
