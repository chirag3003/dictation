package style

// zen is the Zen browser's App ID.
const zen = "app.zen_browser.zen"

const chatInstructions = "Casual chat. Keep fragments, slang, contractions and all details. Use normal punctuation between sentences. Omit only the final period, keeping question marks, exclamations and abbreviations. No added emoji."
const taskInstructions = "Tasks. Keep a single task on one line without a final period. Use dash lines for independent tasks. Keep subtasks, owners, deadlines and conditions with the right task. Never infer dates, priority or assignments."
const emailInstructions = "Email. Use complete sentences. When dictated, end the greeting with a comma and put a signature name below the closing. Separate greeting, body and closing with blank lines. Keep brief replies brief. Never supply a subject, greeting, pleasantries or signature."

func websites(titles ...string) []Match {
	var matches []Match
	for _, app := range []string{"firefox", "google-chrome", zen} {
		for _, title := range titles {
			matches = append(matches, Match{App: app, Title: title})
		}
	}
	return matches
}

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
		Instructions: emailInstructions,
		Examples: []Example{
			{Spoken: "Hi Lee I got your message I'll call tonight best Mia.", Expected: "Hi Lee,\n\nI got your message. I'll call tonight.\n\nBest,\nMia"},
			{Spoken: "Please send the slides thanks.", Expected: "Please send the slides. Thanks."},
			{Spoken: "Hello Jo did the order arrive.", Expected: "Hello Jo,\n\nDid the order arrive?"},
			{Spoken: "Hi all bring two things a pen and a notebook.", Expected: "Hi all,\n\nBring two things:\n- a pen\n- a notebook"},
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
		Instructions: chatInstructions,
		Examples: []Example{
			{Spoken: "Sounds good I'll call in 5.", Expected: "Sounds good, I'll call in 5"},
			{Spoken: "I'm running late can you start.", Expected: "I'm running late. Can you start?"},
			{Spoken: "Yep.", Expected: "Yep"},
		},
	},
	{
		ID: "coding-agent", Name: "Coding agent",
		Matches:      []Match{{App: "org.gnome.Ptyxis", Title: "claude"}, {App: "org.gnome.Ptyxis", Title: "opencode"}, {App: "org.gnome.Terminal", Title: "claude"}, {App: "org.gnome.Terminal", Title: "opencode"}},
		Instructions: "Coding agent prompt. Preserve every constraint and the order of operations. Keep exact identifier case, commands, flags, versions and paths. Join spoken symbols inside technical names. Separate distinct requests with periods. No Markdown, quotes around code or explanations.",
		Examples: []Example{
			{Spoken: "Check lib slash store dot py don't edit it.", Expected: "Check lib/store.py. Don't edit it."},
			{Spoken: "Run npm test double dash watch.", Expected: "Run npm test --watch."},
			{Spoken: "Why does getUser return null.", Expected: "Why does getUser return null?"},
		},
	},
	{
		ID: "social", Name: "Social post",
		Matches: []Match{
			{App: "firefox", Title: "LinkedIn"}, {App: "firefox", Title: " / X"},
			{App: "google-chrome", Title: "LinkedIn"}, {App: "google-chrome", Title: " / X"},
			{App: zen, Title: "LinkedIn"}, {App: zen, Title: " / X"},
		},
		Instructions: "Social post. Keep fragments, contractions and the speaker's voice. Group one or two related sentences per paragraph. Break before a change in time, idea or contrast. Keep short thoughts together. No invented hooks, hashtags, emoji, hype or calls to action.",
		Examples: []Example{
			{Spoken: "A year ago I couldn't read music now I play every weekend.", Expected: "A year ago, I couldn't read music.\n\nNow I play every weekend."},
			{Spoken: "I think we're almost there.", Expected: "I think we're almost there."},
		},
		Formatting:      true,
		MayRewrite:      true,
		ShortParagraphs: true,
	},
	{
		ID: "notes", Name: "Notes", Formatting: true,
		Matches:      []Match{{App: "obsidian"}, {App: "md.obsidian.Obsidian"}, {App: "net.cozic.joplin_desktop"}},
		Instructions: "Notes. Preserve fragments, observations and open questions. Keep spoken labels above their items. Separate distinct points without splitting a single thought. Never invent headings, decisions or conclusions.",
		Examples: []Example{
			{"Ideas offline search better filters and bookmarks.", "Ideas:\n- offline search\n- better filters\n- bookmarks"},
			{"Maybe a caching issue needs more testing.", "Maybe a caching issue. Needs more testing."},
		},
	},
	{
		ID: "ai-assistant", Name: "AI assistant", Formatting: true,
		Matches:      websites("ChatGPT", " - Claude", "Google Gemini", "Perplexity"),
		Instructions: "Prompt for an AI assistant. Preserve context, quoted text, requirements and exclusions. Separate background from the request when distinct. Keep questions as questions. Do not solve the task, expand it or invent headings.",
		Examples: []Example{
			{"I'm learning French give me a quiz don't show the answers.", "I'm learning French.\n\nGive me a quiz. Don't show the answers."},
			{"Compare these options cost speed and reliability.", "Compare these options:\n- cost\n- speed\n- reliability"},
		},
	},
	{
		ID: "tasks", Name: "Tasks", Formatting: true,
		Matches:      []Match{{App: "com.todoist.Todoist"}, {App: "todoist"}, {App: "com.ticktick.TickTick"}},
		Instructions: taskInstructions,
		Examples: []Example{
			{"Ask Ben to call the plumber on Monday.", "Ask Ben to call the plumber on Monday"},
			{"Book the hotel renew my license and email Jess.", "- Book the hotel\n- Renew my license\n- Email Jess"},
		},
	},
	{
		ID: DefaultID, Name: "Default",
		Instructions: "Natural written speech. Keep the speaker's tone. Separate complete thoughts with periods. Keep ordinary series inline. Convert clearly dictated file names to their written form.",
		Examples: []Example{
			{"Let's meet Friday no wait Saturday morning.", "Let's meet Saturday morning."},
			{"The call ended I'll send the notes.", "The call ended. I'll send the notes."},
			{"I ordered soup and bread.", "I ordered soup and bread."},
		},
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
