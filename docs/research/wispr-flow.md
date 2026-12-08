# Competitor deep-dive: Wispr Flow

Retrieved: 2026-12-08. All claims link to the page they come from. Sources are first-party (wisprflow.ai, docs.wisprflow.ai, trust.wispr.ai, Wispr's own app store listings) unless marked **[secondary]**. Prices and numbers are as listed on the retrieval date. Accuracy and speed figures are Wispr's own claims and have not been checked independently.

---

## 1. What it is and who makes it

- Wispr Flow is an AI voice dictation app that "turns speech into clear, polished writing in every app". The pitch is "4x faster than typing" (45 wpm typing vs 220 wpm with Flow) ([home](https://wisprflow.ai/)).
- The product now has two parts: **Dictation** and **Notetaker**, an AI meeting recorder with no bot that joins the call. One subscription covers both, and both are on the free plan ([home FAQ](https://wisprflow.ai/); [pricing](https://wisprflow.ai/pricing)).
- The company is Wispr AI, Inc. ([App Store listing](https://apps.apple.com/us/app/wispr-flow/id6497229487)). It calls itself "The Voice Interface Company" and says its mission is to move people from screen-first to voice-first computing ([about](https://wisprflow.ai/about)). The founder named on the About page and the funding post is Tanay Kothari ([about](https://wisprflow.ai/about); [funding post](https://wisprflow.ai/new-funding)).
- **Funding (first-party):** a Nov 20, 2025 post announces $25M in new funding led by Notable Capital, with Steven Bartlett's Flight Fund participating, for **$81M total**. The round came "just four months after Series A". Hans Tung (Notable) joined the board ([funding post](https://wisprflow.ai/new-funding)). Investors listed on the About page: Menlo, 8VC, NEA, MVP Ventures, Neo, AIX, Notable, plus angels including Kevin Weil (OpenAI) and Rahul Vohra (Superhuman) ([about](https://wisprflow.ai/about)).
  - **[secondary]** The Series A was $30M from Menlo Ventures, per TechCrunch, Jun 24, 2025. Wispr links this article from its [developers page](https://wisprflow.ai/developers) ([TechCrunch](https://techcrunch.com/2025/06/24/wispr-flow-raises-30m-from-menlo-ventures-for-its-ai-powered-dictation-app/)). PR Newswire also reports "40 percent month-over-month growth in both users and ARR" ([PR Newswire](https://www.prnewswire.com/news-releases/wispr-raises-25m-to-build-its-voice-operating-system-302621858.html)).
  - A $700M valuation appears only in search snippets of social posts. **Not verified.**
- **Usage claims from Wispr:** "after six months, the average person writes nearly three-quarters of their characters by voice", and Flow is "five times faster than typing" ([funding post](https://wisprflow.ai/new-funding)).
- **Strategy signal:** Wispr says it builds "our own models and infrastructure rather than relying solely on general-purpose LLMs", and lists "sub-audible speech" among its research problems ([funding post](https://wisprflow.ai/new-funding)). It runs a research group, the "Wispr Advanced Interfaces Lab" ([Canto-2](https://wisprflow.ai/canto-2)). It also sells its own hardware, the "Wispr Flow Mic", a USB gooseneck mic ([microphones](https://wisprflow.ai/microphones)).
- **Recognition:** Google Play's Best of 2026, "Best Innovative App" ([Play listing](https://play.google.com/store/apps/details?id=com.wispr.flowapp); [about](https://wisprflow.ai/about)). Apple featured it in "Apps We Love" ([App Store](https://apps.apple.com/us/app/wispr-flow/id6497229487)).

## 2. Platforms and system requirements

- **Dictation:** Mac, Windows, iPhone and Android. **Notetaker:** Mac, Windows and iPhone, with Android "on the roadmap" ([pricing](https://wisprflow.ai/pricing)).

| Platform | Requirement | Memory and free storage |
|---|---|---|
| Mac | macOS 12+; Apple Silicon or Intel (separate builds) | 8 GB RAM recommended; ~500 MB |
| Windows dictation | Windows 10/11, **x64 only**. ARM and Snapdragon are unsupported | 8 GB RAM recommended; ~200 MB |
| Windows Notetaker | Windows 10/11 | 16 GB RAM, 2 GB free |
| iPhone | iOS 18.3+, iPhone only, portrait only | 4 GB RAM recommended; ~250 MB |
| Android | Android 13+, phone with an accelerometer | 6 GB RAM recommended; ~500 MB |

Source: [Supported devices and system requirements](https://docs.wisprflow.ai/articles/1036674442-supported-devices-and-system-requirements).

- **Not supported:** iPad, **Linux**, Chromebooks, virtual machines and remote desktop environments ([requirements](https://docs.wisprflow.ai/articles/1036674442-supported-devices-and-system-requirements)). "There is no native Linux application." In WSL, Linux VMs and SSH sessions, Flow transcribes the speech but you must paste it yourself with "Paste last transcript" ([Linux/WSL article](https://docs.wisprflow.ai/articles/6478598909-using-flow-with-linux-wsl-and-terminal-applications)).
  - Wispr's own docs disagree here. The help center also has a "Use Flow with remote desktops (Citrix, RDP, VDI)" article ([collection index](https://docs.wisprflow.ai/collections/7303194563-using_wispr_flow)), and the changelog lists VDI mic redirects as supported inputs ([what's new, Aug 21 2026](https://wisprflow.ai/whats-new)). I did not read that article.
- **Permissions:**
  - Mac: Microphone and Accessibility. Accessibility is what lets Flow insert text. Hands-free also needs Input Monitoring.
  - Windows: Microphone only.
  - iPhone: a system keyboard with Full Access.
  - Android: Microphone, Display over other apps, and an Accessibility service.
  - Sources: [requirements](https://docs.wisprflow.ai/articles/1036674442-supported-devices-and-system-requirements); [hands-free](https://docs.wisprflow.ai/articles/6391241694-use-flow-hands-free).
- **Distribution:** desktop installers are downloaded directly. Windows has per-user and machine-wide installers ([requirements](https://docs.wisprflow.ai/articles/1036674442-supported-devices-and-system-requirements)). Enterprise MDM deployment is documented ([getting started collection](https://docs.wisprflow.ai/collections/2654500357-getting_started-1)). **I found no Mac App Store or Microsoft Store listing**, so its absence is not confirmed.
- **Store stats as of 2026-12-08:**
  - iOS: 4.8 stars from 21K ratings; #55 in Productivity; 250.5 MB ([App Store](https://apps.apple.com/us/app/wispr-flow/id6497229487)).
  - Android: 4.6 stars from about 21.1K ratings; 1M+ installs; version 2.8.8, updated Nov 19, 2026; first released Feb 13, 2026 ([Google Play](https://play.google.com/store/apps/details?id=com.wispr.flowapp)).

## 3. Core dictation UX

### Hotkeys: push-to-talk vs hands-free (desktop)

| Platform | Push-to-talk (hold) | Hands-free (toggle) | Command Mode |
|---|---|---|---|
| Mac | `Fn` | `Fn + Space` | `Fn + Ctrl` |
| Mac without Fn | `Ctrl + Opt` | `Ctrl + Opt + Space` | `Cmd + Ctrl + Opt` |
| Windows | `Ctrl + Win` | `Ctrl + Win + Space` | `Ctrl + Win + Alt` |

Sources: [hands-free](https://docs.wisprflow.ai/articles/6391241694-use-flow-hands-free); [Command Mode](https://docs.wisprflow.ai/articles/4816967992-how-to-use-command-mode).

- **Hands-free:** double-tapping the push-to-talk key within 0.5 s also toggles hands-free. The dedicated hands-free shortcut can be deleted ([hands-free](https://docs.wisprflow.ai/articles/6391241694-use-flow-hands-free); [what's new, Aug 21 2026](https://wisprflow.ai/whats-new)).
- **Cancel:** `Esc` cancels, and an Undo option retries the transcript. Pressing the shortcut again within 0.5 s of starting also cancels ([hands-free](https://docs.wisprflow.ai/articles/6391241694-use-flow-hands-free)).
- **Custom shortcuts:** up to 3 keys or a mouse button, with up to 4 bindings per action ([Command Mode](https://docs.wisprflow.ai/articles/4816967992-how-to-use-command-mode)).
- **Flow Bar:** an on-screen bar you can click to start or stop. You can drag it to the left or right edge, and it remembers its position ([hands-free](https://docs.wisprflow.ai/articles/6391241694-use-flow-hands-free); [what's new, Jul 9 2026](https://wisprflow.ai/whats-new)). There is a start sound once the mic is recording ([hands-free](https://docs.wisprflow.ai/articles/6391241694-use-flow-hands-free)).
- **Session limits:**
  - Desktop: warns at 19 min and stops at **20 min**. It transcribes the audio rather than discarding it.
  - iOS keyboard and Android: **5 min** limit.
  - Source: [hands-free](https://docs.wisprflow.ai/articles/6391241694-use-flow-hands-free).
- **Batch, not streaming:** Flow inserts the transcript when you finish speaking. I found nothing saying text appears live as you talk ([hands-free](https://docs.wisprflow.ai/articles/6391241694-use-flow-hands-free)).

### How text gets inserted ("works in any app")

- **The claim:** "Flow types wherever your cursor is … no setup or integrations." It names Gmail, Slack, iMessage, Notion, terminals, code editors, ChatGPT, Claude and Cursor ([home FAQ](https://wisprflow.ai/)).
- **Desktop mechanism: clipboard and paste.**
  - The transcript is pasted into the focused field ([hands-free](https://docs.wisprflow.ai/articles/6391241694-use-flow-hands-free)).
  - On Mac, Flow saves your clipboard, pastes, then restores the clipboard. Complex clipboard contents may come back as text or image only ([hands-free](https://docs.wisprflow.ai/articles/6391241694-use-flow-hands-free)).
  - In Cursor, VS Code and Windsurf on Windows, Flow pastes with `Shift+Insert` instead of `Ctrl+V` ([IDE article](https://docs.wisprflow.ai/articles/6434410694-use-flow-with-cursor-vs-code-and-other-ides)).
  - Windows marks Flow's clipboard writes as sensitive, so they stay out of Win+V history and cloud clipboard sync ([Linux/WSL article](https://docs.wisprflow.ai/articles/6478598909-using-flow-with-linux-wsl-and-terminal-applications)).
  - If the target app runs elevated, Flow must also run as Administrator ([Linux/WSL article](https://docs.wisprflow.ai/articles/6478598909-using-flow-with-linux-wsl-and-terminal-applications)).
- **Recovery:** "Paste Last Transcript" (`Ctrl+Cmd+V` on Mac, `Alt+Shift+Z` on Windows) and "Copy last transcript". Failed pastes produce a notice with a Copy button ([hands-free](https://docs.wisprflow.ai/articles/6391241694-use-flow-hands-free)).
- **iOS:** dictation runs through a custom **Flow keyboard** with Full Access. Recording happens in the keyboard. Flow switches to another keyboard in numeric, phone and email fields ([hands-free](https://docs.wisprflow.ai/articles/6391241694-use-flow-hands-free)). An "auto-switchback" returns you to the host app after dictating ([what's new, v1.63](https://wisprflow.ai/whats-new)).
- **Android:** a floating **Flow Bubble** appears when a text field is focused. Text is inserted through the Android Accessibility Service, "because Android does not provide a standard API for third-party apps to detect text field focus or insert text into other apps" ([Play listing](https://play.google.com/store/apps/details?id=com.wispr.flowapp)). The bubble is hidden in banking/UPI apps, password fields and numeric fields ([hands-free](https://docs.wisprflow.ai/articles/6391241694-use-flow-hands-free)).
- **History:** past dictations can be replayed (audio is kept 14 days) and retried. "Undo AI edit" restores the raw transcript ([what's new, Aug 5 2026](https://wisprflow.ai/whats-new); [Auto Cleanup](https://docs.wisprflow.ai/articles/4283510616-auto-cleanup-control-how-much-flow-edits-your-dictation-beta)).

## 4. AI features

### Auto-cleanup, filler removal, backtrack

- **Marketing claim:** Flow "automatically removes filler words, adds punctuation, and formats your writing". The homepage demo labels "Filler identified", "Correction identified" and "Repetition identified" ([home](https://wisprflow.ai/)).
- **Auto Cleanup levels (Beta, Mac and Windows)** ([Auto Cleanup](https://docs.wisprflow.ai/articles/4283510616-auto-cleanup-control-how-much-flow-edits-your-dictation-beta)):
  - **None:** raw transcript.
  - **Light** (default): removes fillers and fixes grammar.
  - **Medium:** may also reword for clarity and concision.
  - "High" and "Full" levels were retired.
  - In Jul 2026 Wispr said the biggest recent accuracy complaints came from an over-aggressive Auto Cleanup setting ([what's new, Jul 9 2026](https://wisprflow.ai/whats-new)).
- **Backtrack** ([Smart Formatting & Backtrack](https://docs.wisprflow.ai/articles/5373093536-how-do-i-use-smart-formatting-and-backtrack)):
  - Triggered by phrases like "actually", "scratch that" or "never mind", or by restating what you meant.
  - Uses the full dictation as context and removes the whole abandoned attempt. Example: "coffee at 2 actually 3" becomes "coffee at 3".
  - Only clear self-corrections are removed.
- **Smart Formatting** ([same article](https://docs.wisprflow.ai/articles/5373093536-how-do-i-use-smart-formatting-and-backtrack)):
  - Automatic punctuation, and paragraph breaks at topic shifts.
  - Lists created from "one… two…" or "first… second…".
  - Spoken punctuation ("comma", "new line", "new paragraph") takes precedence over automatic punctuation.
  - Flow avoids inserting em dashes automatically.
  - Android has no formatting toggle.
- **Literal handling:** URLs, emails and file names are pasted exactly as spoken. Brand names are corrected, e.g. "cloud code" becomes Claude Code ([Auto Cleanup](https://docs.wisprflow.ai/articles/4283510616-auto-cleanup-control-how-much-flow-edits-your-dictation-beta)).
- **Where formatting is skipped:** dictations into AI apps, coding-agent terminals and Command Mode get **unformatted** text by design ([Smart Formatting](https://docs.wisprflow.ai/articles/5373093536-how-do-i-use-smart-formatting-and-backtrack)).

### Tone and Styles per app

- **Categories:** Flow detects the target app's category: Personal messages, Work messages, Email, Other ([Styles](https://docs.wisprflow.ai/articles/2368263928-how-to-setup-flow-styles)).
- **Styles:** Formal, Casual, very casual (Personal only) and Excited! (Work, Email, Other). Desktop defaults every category to Formal. Style formatting applies **in English only** ([Styles](https://docs.wisprflow.ai/articles/2368263928-how-to-setup-flow-styles)).
- **Trailing periods:** the style decides whether a message ends with a period in messaging apps ([Smart Formatting](https://docs.wisprflow.ai/articles/5373093536-how-do-i-use-smart-formatting-and-backtrack)).
- **Context used:** "Wispr always uses information about the app you are dictating in (e.g. app name) to format messages … It also takes into account the surrounding textbox content" ([data controls](https://wisprflow.ai/data-controls)). An optional "Context Awareness" setting reads relevant text from the active window to improve accuracy ([data controls](https://wisprflow.ai/data-controls)).
- **Voice Profile:** unlocks after 2,000 dictated words, with later milestones at 5k, 10k and 20k words ([Auto Cleanup](https://docs.wisprflow.ai/articles/4283510616-auto-cleanup-control-how-much-flow-edits-your-dictation-beta)). Its exact effect is not documented in the pages I read.

### Command Mode (voice editing)

- **What it does:** rewrite selected text, draft new text, or search the web with a spoken instruction. Mac and Windows; off by default under Settings → Experimental ([Command Mode](https://docs.wisprflow.ai/articles/4816967992-how-to-use-command-mode)).
- **Who gets it:** **paid plans or trials only**. The page shows "Flow commands only available on Flow Pro" ([Command Mode](https://docs.wisprflow.ai/articles/4816967992-how-to-use-command-mode)).
- **How it works** ([Command Mode](https://docs.wisprflow.ai/articles/4816967992-how-to-use-command-mode)):
  - Hold the dedicated shortcut and speak; no wake word.
  - The result replaces the selection or is inserted at the cursor.
  - Examples: "make this more concise", "turn this into bullet points", "translate this into Spanish", "reply saying I can do Thursday".
  - Searches open Perplexity in the browser.
  - "Hey Flow" prefixes still work. On iOS, in-place editing "is not currently working".

### Transforms and custom prompts (Beta, desktop)

- **What it does:** select text (1–3,000 words), press a shortcut, and the rewrite replaces your selection ([Transforms](https://docs.wisprflow.ai/articles/8068950331-how-to-use-transforms-beta)).
- **Built-in transforms** ([Transforms](https://docs.wisprflow.ai/articles/8068950331-how-to-use-transforms-beta)):
  - **Polish** (`Opt+1` / `Win+Alt+1`), with toggles for concise, clarity, reorder, structure and maintain tone.
  - **Prompt Engineer** (`Opt+2`), which turns rambling speech into a structured AI prompt.
- **Customization:** up to 8 custom transforms, each with a name, prompt and shortcut. Up to 5 writing samples per prompt (50–500 words each). "Auto Apply After Dictation" can run a transform automatically ([Transforms](https://docs.wisprflow.ai/articles/8068950331-how-to-use-transforms-beta)).

### Personal dictionary

- **Learning:** Flow learns words automatically and lets you add them yourself ([home](https://wisprflow.ai/)). With "Auto-add to Dictionary" on, Flow watches the text box after pasting, and a spelling you correct is added automatically ([data controls](https://wisprflow.ai/data-controls)).
- **Entries:** a plain word, or a misspelling → correction rule. Limit is 60 characters per field. CSV import takes up to 1,000 items / 3 MB. Entries sync across devices. Android uses only the 200 most recently modified words ([dictionary](https://docs.wisprflow.ai/articles/4052411709-teach-flow-your-words-with-the-dictionary)).
- **Teams:** shared dictionaries for the whole org or a department, gated by admin approval ([what's new, Sep 4 2026](https://wisprflow.ai/whats-new); [dictionary](https://docs.wisprflow.ai/articles/4052411709-teach-flow-your-words-with-the-dictionary)).
- **In the model:** dictionary entries are fed to the speech model as context. Canto-2 is benchmarked with dictionaries of 1,000–2,000 entries ([Canto-2](https://wisprflow.ai/canto-2)).

### Snippets (voice text expansion)

- **How it works:** say a trigger phrase and Flow replaces it with saved text. Available on every plan ([snippets](https://docs.wisprflow.ai/articles/5784437944-create-and-use-snippets)).
- **Limits:** triggers up to 60 characters. Desktop expansions up to 4,000 characters, with rich text (bold, italic, lists, links) since Jul 2026 ([snippets](https://docs.wisprflow.ai/articles/5784437944-create-and-use-snippets); [what's new, Jul 29 2026](https://wisprflow.ai/whats-new)).
- **No dynamic variables** such as today's date ([snippets](https://docs.wisprflow.ai/articles/5784437944-create-and-use-snippets)).
- **iOS:** the Flow keyboard also expands iOS Text Replacements ([what's new, v2.0.5](https://wisprflow.ai/whats-new)).

### Other

- **Scratchpad:** a notes surface ([help index](https://docs.wisprflow.ai/collections/7303194563-using_wispr_flow)).
- **MCP and app connectors:** listed on the pricing page ([pricing](https://wisprflow.ai/pricing)). The MCP connection exposes **meeting transcripts only, not dictations** ([what's new, Sep 15 2026](https://wisprflow.ai/whats-new)).
- **Notetaker:** meeting recording with speaker names, topic summaries, "Ask" across meetings, Google/Outlook calendar sync, and Otter/Granola import ([home FAQ](https://wisprflow.ai/); [what's new](https://wisprflow.ai/whats-new)).

## 5. Languages, accuracy and speed

- **Coverage:** "100+ languages", with automatic detection so you "can switch between languages naturally" ([home](https://wisprflow.ai/)).
- **Detection is per dictation, not per word.** Only 23 languages can be identified from speech. Others, including Urdu, Hebrew, Ukrainian, Czech, Greek, Tamil and Bengali, must be selected explicitly. Hinglish must be selected explicitly. Android has no auto-detect ([multiple languages](https://docs.wisprflow.ai/articles/3191899797-use-flow-with-multiple-languages)).
- **Wispr's own advice:** "select the specific language you're speaking at that moment rather than relying on auto-detect" ([home FAQ](https://wisprflow.ai/)).
- **Non-English cleanup:** non-English dictations sometimes arrive as raw transcripts without cleanup ([Smart Formatting](https://docs.wisprflow.ai/articles/5373093536-how-do-i-use-smart-formatting-and-backtrack); [Auto Cleanup](https://docs.wisprflow.ai/articles/4283510616-auto-cleanup-control-how-much-flow-edits-your-dictation-beta)).
- **Notetaker:** transcribes in 21 languages ([what's new, Sep 15 2026](https://wisprflow.ai/whats-new)).
- **In-house speech models** (all figures are Wispr's internal benchmarks):
  - **Canto-1** (rolled out Sep 17, 2026): lowest WER on 9.8 hours of real-world English from more than 2,300 speakers, against models from Google, OpenAI, AssemblyAI and Deepgram ([what's new, Sep 17 2026](https://wisprflow.ai/whats-new)).
  - **Canto-2** (Nov 2026): 10x larger than Canto-1 ([Canto-2](https://wisprflow.ai/canto-2)).
    - Recovers 69% of hard dictionary terms, vs 41% for Canto-1, at a similar false-substitution rate.
    - 36% relative WER reduction across 14 languages; average error rate fell from 9.9% to 6.3% ([what's new, Nov 24 2026](https://wisprflow.ai/whats-new)).
    - More than 15% WER reduction on real-world English.
    - Trained with "Entity-GRPO" reinforcement learning plus attention shaping.
    - Rollout: the Americas first; other regions are "underway" ([what's new, Nov 24 2026](https://wisprflow.ai/whats-new)).
  - Wispr also claims #1 on "Voice Arena's independent Dictation Bench" (blog title, Nov 12, 2026; post not read) ([funding post, related articles](https://wisprflow.ai/new-funding)).
- **Speed and reliability:** "Dictation latency is down 30% since the start of the year". Uptime was 99.9% "over the past few weeks" (as of Jul 2026) ([what's new, Jul 9 2026](https://wisprflow.ai/whats-new)). I found no absolute latency figure in milliseconds.

## 6. Developer and coding features

- **Developers page claims:** handles "developer terms, like Supabase or MongoDB", "camelCase, snake_case, and acronyms", and "Tags files in Cursor and Windsurf" ([developers](https://wisprflow.ai/developers)).
- **Variable recognition:** reads visible variable, function and class names from the frontmost IDE. Works in **Cursor, Windsurf and standard VS Code** ([IDE article](https://docs.wisprflow.ai/articles/6434410694-use-flow-with-cursor-vs-code-and-other-ides)).
  - Requires the IDE's **Screen Reader Optimized** mode, because Flow reads the IDE through accessibility APIs.
  - Not supported in VS Code Insiders.
- **File tagging:** saying "index dot ts" or "tag index" inserts `@index.ts` in **Cursor and Windsurf AI chat panels only**. It does not work in VS Code with Copilot ([IDE article](https://docs.wisprflow.ai/articles/6434410694-use-flow-with-cursor-vs-code-and-other-ides)).
- **Directory context:** Flow dynamically captures file and directory names to improve accuracy while coding ([Canto-2](https://wisprflow.ai/canto-2)).
- **Terminals:** works in Terminal.app, iTerm2, Warp, kitty, Alacritty, Ghostty, Windows Terminal, PowerShell and others. Long dictations into the Claude Code and Codex CLIs are pasted in plain-text chunks ([Linux/WSL article](https://docs.wisprflow.ai/articles/6478598909-using-flow-with-linux-wsl-and-terminal-applications); [IDE article](https://docs.wisprflow.ai/articles/6434410694-use-flow-with-cursor-vs-code-and-other-ides)).
  - Warning from Wispr: context-aware formatting "can transform shell commands unexpectedly" ([Linux/WSL article](https://docs.wisprflow.ai/articles/6478598909-using-flow-with-linux-wsl-and-terminal-applications)).
- **Plans:** vibe-coding features are available on all plans ([IDE article](https://docs.wisprflow.ai/articles/6434410694-use-flow-with-cursor-vs-code-and-other-ides)).

## 7. Whisper mode, quiet speech and mic handling

- **No dedicated whisper mode found.** Whispering is presented as normal behavior: "Flow … can handle speech as quiet as a whisper", and the closer the mic, the quieter you can speak ([home FAQ](https://wisprflow.ai/)). The App Store listing advertises "Quiet dictation: Whisper when you don't want to disturb people nearby" ([App Store](https://apps.apple.com/us/app/wispr-flow/id6497229487)). Canto was tuned on noisy and whispered audio ([what's new, Sep 17 2026](https://wisprflow.ai/whats-new)).
- **Bluetooth:** Wispr recommends **against** AirPods and Bluetooth earbuds, which "compress audio and can miss the start of what you say" ([home FAQ](https://wisprflow.ai/); [microphones](https://wisprflow.ai/microphones)).
- **Mic selection** ([what's new, Jun 24 2026](https://wisprflow.ai/whats-new)):
  - Rank your mics once; Flow picks the best available one automatically.
  - It falls back mid-dictation if a device is unplugged.
  - In clamshell mode it switches to an external mic.
- **Virtual mics:** Krisp, NVIDIA Broadcast, BlackHole and VDI redirects are selectable ([what's new, Aug 21 2026](https://wisprflow.ai/whats-new)).
- **Silence warning:** Flow warns right away if the mic picks up no sound ([what's new, Oct 9 2026](https://wisprflow.ai/whats-new)).
- **Hardware:** Wispr sells a USB gooseneck mic aimed at whispering in shared offices ([microphones](https://wisprflow.ai/microphones)).

## 8. Privacy and security

- **Cloud-only transcription:** "Transcription always occurs on the cloud. This is the best way for us to provide accurate, low latency transcription." ([data controls](https://wisprflow.ai/data-controls)). Wispr Flow "is a cloud service, not an on-premise deployment, and it processes and stores customer data in the United States" ([security overview](https://docs.wisprflow.ai/articles/3467817258-security-and-compliance-faq)).
- **Model training:** "Improve the model for everyone" (formerly "Privacy Mode") controls whether audio, transcripts and edits are used to train Wispr's models ([data controls](https://wisprflow.ai/data-controls); [security overview](https://docs.wisprflow.ai/articles/3467817258-security-and-compliance-faq)).
  - **On by default for Free and Pro.** Locked off for Growth and Enterprise.
  - When off, Wispr keeps only metadata: timing, word counts and the app or website used.
- **Third-party AI providers:** "Wispr always maintains zero data retention agreements with all third-party AI providers" for dictation. Some Notetaker features rely on providers without ZDR ([data controls](https://wisprflow.ai/data-controls)).
- **Providers and subprocessors** (Trust Center list, updated Oct 29, 2026) ([Trust Center](https://trust.wispr.ai/)):
  - Speech: Wispr's own speech models (Canto), with dictation routed through Google infrastructure "without storing it".
  - **ElevenLabs** transcribes "languages outside Wispr's primary set".
  - **Soniox** and **Meta** handle Notetaker transcription.
  - Language processing: **OpenAI**, **Anthropic**, **Cerebras**, and **OpenRouter** (routes Notetaker queries to Anthropic and Google).
  - Infrastructure: AWS, Baseten, Modal, Google, Mithril (model training), Vercel, Cloudflare and Supabase (auth).
  - Analytics: Segment, PostHog, ClickHouse, Hex.
- **Retention:**
  - Desktop dictation audio is kept locally for 14 days for playback and retry ([Auto Cleanup](https://docs.wisprflow.ai/articles/4283510616-auto-cleanup-control-how-much-flow-edits-your-dictation-beta)).
  - Notetaker meeting audio uploaded to Wispr is deleted after 7 days; transcripts and summaries remain ([security overview](https://docs.wisprflow.ai/articles/3467817258-security-and-compliance-faq)).
  - The "Dictation cloud storage" toggle "doesn't currently change what Wispr stores" ([security overview](https://docs.wisprflow.ai/articles/3467817258-security-and-compliance-faq)).
  - Users or orgs can set storage to "never store", which disables history and retry ([hands-free](https://docs.wisprflow.ai/articles/6391241694-use-flow-hands-free)).
- **Encryption:** TLS in transit and encryption at rest. It is "not end-to-end encrypted". Wispr manages the keys; **customer-managed keys are not supported** ([security overview](https://docs.wisprflow.ai/articles/3467817258-security-and-compliance-faq)).
- **Compliance:** SOC 2 Type II and ISO 27001 on every plan. "HIPAA-ready" with a signed BAA on Growth and Enterprise ([pricing](https://wisprflow.ai/pricing)). Notetaker was **not** in scope for the SOC 2 or ISO audits ([security overview](https://docs.wisprflow.ai/articles/3467817258-security-and-compliance-faq)).
- **User controls:** data export as a ZIP of up to 2 GB, and data deletion without closing the account ([security overview](https://docs.wisprflow.ai/articles/3467817258-security-and-compliance-faq)).
- **App Store privacy label:** "Identifiers" and "Usage Data" may be used to **track** users across other companies' apps and sites. Contact info, identifiers, usage and diagnostics are linked to identity ([App Store](https://apps.apple.com/us/app/wispr-flow/id6497229487)).

## 9. Pricing (as listed 2026-12-08)

| Plan | Monthly | Annual (per month, billed annually) | Key inclusions |
|---|---|---|---|
| **Free** | $0 | $0 | Dictation in any app with a **weekly limit of 2,000 words**; Notetaker with 30-day history; personal dictionary and snippets |
| **Pro** | **$15**/person | **$12**/person | Unlimited dictation; unlimited Notetaker history; MCP and app connectors; shared workspace and billing; Command Mode |
| **Growth** | $23 collaboration seat / **$33** full seat | $18 limited / **$26** full | SSO/SAML; org-wide controls; department management; usage reporting; HIPAA BAA; model training locked off |
| **Enterprise** | Custom (annual only) | Custom | SCIM, audit logs, MDM, block dictation in chosen apps, free IT admin seats, custom MSA/DPA |

Sources: [pricing](https://wisprflow.ai/pricing); 2,000 words/week from [home FAQ](https://wisprflow.ai/); Command Mode gating from [Command Mode](https://docs.wisprflow.ai/articles/4816967992-how-to-use-command-mode).

- **Discounts:** students 50% off, educators 40% off, non-profits discounted ([pricing FAQ](https://wisprflow.ai/pricing)). A 40% accessibility discount and senior pricing are mentioned on the Play listing ([Google Play](https://play.google.com/store/apps/details?id=com.wispr.flowapp)).
- **iOS in-app prices:** Pro Monthly $15.00, Pro Annual $143.99, **Pro Weekly $4.49**, Student Monthly $7.49, Student Annual $72.00 ([App Store](https://apps.apple.com/us/app/wispr-flow/id6497229487)).
- **Team trials:** each new team member gets a 14-day trial before billing ([developers](https://wisprflow.ai/developers); [what's new, Aug 21 2026](https://wisprflow.ai/whats-new)).
- **Free-tier reset:** the weekly allowance resets on Sunday ([hands-free](https://docs.wisprflow.ai/articles/6391241694-use-flow-hands-free)).

## 10. Team and enterprise features

- **Pro teams:** no seat minimum; shared dictionary and snippets; centralized billing; basic usage dashboards; a leaderboard ([pricing FAQ](https://wisprflow.ai/pricing); [what's new, Jul 29 2026](https://wisprflow.ai/whats-new)).
- **Growth:** self-serve purchase, launched Aug 2026, with dictation-only or Notetaker-bundled options ([what's new, Aug 28 2026](https://wisprflow.ai/whats-new)).
- **Enterprise controls:**
  - SCIM, SSO via WorkOS, audit logs (membership, domains, note access including MCP reads), and MDM auto-update policy ([what's new, Oct 2 2026](https://wisprflow.ai/whats-new); [Trust Center](https://trust.wispr.ai/); [getting started](https://docs.wisprflow.ai/collections/2654500357-getting_started-1)).
  - Admins can disable Snippets, Dictionary editing, Transforms or Notetaker org-wide ([snippets](https://docs.wisprflow.ai/articles/5784437944-create-and-use-snippets); [Transforms](https://docs.wisprflow.ai/articles/8068950331-how-to-use-transforms-beta); [what's new, Aug 28 2026](https://wisprflow.ai/whats-new)).
  - Also: "Block dictation in chosen apps", domain capture, and Notetaker consent/disclosure controls ([pricing](https://wisprflow.ai/pricing)).

## 11. Recent changelog highlights (Jun–Dec 2026)

From [What's new](https://wisprflow.ai/whats-new) unless noted.

- **Dec 3:** iOS Notetaker can be started from widgets and the Action Button.
- **Nov 24:** **Canto-2** speech model ships, Americas first.
- **Nov 19:** **Notetaker on iOS**. Offline recordings are transcribed once you reconnect.
- **Oct 19:** dark mode on desktop.
- **Oct 9:**
  - Warning when the mic picks up no sound.
  - Prompt to add a newly detected language.
  - Notetaker speaker detection in Teams and Google Meet.
- **Oct 2:** model training is forced off for Growth and Enterprise; audit logs expanded.
- **Sep 17:** **Canto** (first in-house speech model) rolls out to everyone.
- **Sep 15:** Notetaker on Windows; Gemini, Claude and ChatGPT connections via MCP.
- **Aug 21:**
  - Virtual mic support.
  - Shortcut UX: double-tap push-to-talk for hands-free.
  - Windows starts quietly at login.
- **Aug 5:** **Notetaker launches on Mac**; audio playback in dictation history.
- **Jul 29:** rich-text snippets; leaderboard for Pro teams.
- **Jul 9:** reliability update (99.9% uptime, latency down 30%); movable Flow Bar; Canadian English.
- **Jun 24:** fixed formatting regressions caused by older models being routed some traffic; ranked auto mic selection; clamshell support.
- **Jun 17:** "Rapid growth … strained our infrastructure": slower dictation, lower accuracy, sign-in trouble.

## 12. Observed limitations and gaps (from sources only)

- **Internet required for transcription.** It is always in the cloud ([data controls](https://wisprflow.ai/data-controls)).
  - Android: dictation is blocked offline ("No internet. Try again later.").
  - Desktop: saves the audio and retries later ([hands-free](https://docs.wisprflow.ai/articles/6391241694-use-flow-hands-free)).
  - The help center lists "iOS missing audio chunks during unstable internet" as a known issue ([known issues](https://docs.wisprflow.ai/collections/5686269587-known_issues)).
- **No local or on-device option, no on-prem deployment, no customer-managed keys.** US-only data processing ([security overview](https://docs.wisprflow.ai/articles/3467817258-security-and-compliance-faq)).
- **Training opt-out, not opt-in.** Training use is on by default for Free and Pro ([security overview](https://docs.wisprflow.ai/articles/3467817258-security-and-compliance-faq)).
- **No Linux, ChromeOS, iPad, Windows on ARM, VMs or remote desktops.** Some docs contradict this for VDI; see §2 ([requirements](https://docs.wisprflow.ai/articles/1036674442-supported-devices-and-system-requirements)).
- **Session caps:** 20 min on desktop, 5 min on mobile ([hands-free](https://docs.wisprflow.ai/articles/6391241694-use-flow-hands-free)).
- **Language limits:**
  - Detection is per dictation, not code-switching within a sentence.
  - Many languages need explicit selection.
  - Styles are English-only.
  - Non-English output sometimes skips cleanup.
  - Sources: [multiple languages](https://docs.wisprflow.ai/articles/3191899797-use-flow-with-multiple-languages); [Styles](https://docs.wisprflow.ai/articles/2368263928-how-to-setup-flow-styles); [Auto Cleanup](https://docs.wisprflow.ai/articles/4283510616-auto-cleanup-control-how-much-flow-edits-your-dictation-beta).
- **Clipboard-paste insertion is fragile.** Wispr documents failed pastes, clipboard restore edge cases, elevated-privilege apps and non-QWERTY layouts ("Flow fails to detect text fields or inserts incorrectly on non-QWERTY keyboard layouts") ([hands-free](https://docs.wisprflow.ai/articles/6391241694-use-flow-hands-free); [known issues](https://docs.wisprflow.ai/collections/5686269587-known_issues)). Missing first words is also a known issue ([known issues](https://docs.wisprflow.ai/collections/5686269587-known_issues)).
- **Coding features are tied to specific IDEs.** File tagging works only in Cursor and Windsurf, and variable recognition needs screen-reader mode ([IDE article](https://docs.wisprflow.ai/articles/6434410694-use-flow-with-cursor-vs-code-and-other-ides)).
- **Weaker mobile parity:**
  - iOS Command Mode editing does not work.
  - Android has no formatting toggle and no auto-detect, and uses only 200 dictionary words.
  - Sources: [Command Mode](https://docs.wisprflow.ai/articles/4816967992-how-to-use-command-mode); [Smart Formatting](https://docs.wisprflow.ai/articles/5373093536-how-do-i-use-smart-formatting-and-backtrack); [dictionary](https://docs.wisprflow.ai/articles/4052411709-teach-flow-your-words-with-the-dictionary).
  - **[user reviews on Wispr's App Store page, anecdotal]:** iPhone app-switching friction, and a mic that stays live affecting battery and privacy ([App Store](https://apps.apple.com/us/app/wispr-flow/id6497229487)).
- **Reliability and quality regressions admitted in the 2026 changelog:** infrastructure strain, model routing inconsistencies, and over-aggressive cleanup ([what's new](https://wisprflow.ai/whats-new)).
- **Free tier is capped** at 2,000 words/week, and Command Mode needs Pro ([home FAQ](https://wisprflow.ai/); [Command Mode](https://docs.wisprflow.ai/articles/4816967992-how-to-use-command-mode)).

## 13. Not verified / gaps in this research

- Mac App Store and Microsoft Store listings: none found. Desktop appears to be direct download only, but I did not confirm this.
- The $700M valuation and the Series A amount come only from secondary sources or search snippets.
- I did not read the Terms of Service, Privacy Policy, Business page, Voice Arena post, remote-desktop (Citrix/RDP/VDI) article, Notetaker docs or blog archive. The changelog was read back to mid-Jun 2026 only.
- All accuracy, WER and latency figures are Wispr's internal benchmarks. No independent check was made.
- Which LLM does dictation cleanup (OpenAI, Anthropic or Cerebras-hosted) is not stated per feature. Only the subprocessor categories are public.
- I found no absolute end-to-end latency number in milliseconds.

---

## 14. Implications for our dictation app (ANALYSIS, not sourced fact)

> This section is our own interpretation of the findings above.

**Table-stakes features to match**

1. Global push-to-talk hotkey plus a hands-free toggle (double-tap), Esc to cancel, a small floating status bar and start/stop sounds.
2. Text insertion into any focused field, with robust recovery: a "paste last transcript" hotkey, clipboard save and restore, and a history with retry from saved audio.
3. An LLM cleanup pass:
   - Filler removal and backtrack/self-correction.
   - Auto punctuation and lists, with spoken punctuation overrides.
   - A cleanup-strength setting (None / Light / Medium).
   - One-click "undo AI edit" back to the raw transcript.
4. App-aware formatting: detect the frontmost app category and adjust tone and trailing periods. Skip formatting for terminals and AI chat boxes.
5. A personal dictionary (words plus misspelling → correction), with auto-learning from user edits, and voice snippets.
6. Multilingual support with explicit language pinning. Auto-detect alone is not reliable enough, as Wispr itself admits.
7. A Command Mode: select text, hold a key, speak an instruction, and the selection is replaced.
8. Mic management: ranked device priority, hot-plug fallback and a no-audio warning.

**Differentiation opportunities**

1. **Local or offline-first processing.** Wispr is explicitly cloud-only, US-only, with training on by default for Free and Pro. An on-device ASR model (e.g. whisper.cpp or a similar Go-callable engine) and an optional local LLM cleanup step would give:
   - privacy-by-default with zero data leaving the machine;
   - offline use, which Wispr's Android app blocks outright;
   - no 20-min or 5-min caps;
   - no weekly word cap, since marginal cost is about zero.

   Pair this with optional bring-your-own-key cloud models for users who want maximum accuracy.
2. **Linux, as a first-class platform.** Wispr has no Linux app and fails in WSL, VMs and SSH. A Go codebase is well-suited to a native Linux daemon (X11 and Wayland input injection, PipeWire/PulseAudio capture). That is a clear unserved segment, especially among developers.
3. **Developer depth without IDE lock-in.**
   - Terminal-safe mode, so shell commands are never "formatted".
   - Identifier casing (camelCase/snake_case) in any editor through LSP or file-system context, not only Cursor and Windsurf via screen-reader mode.
   - First-class support for Claude Code and Codex CLI.
4. **Transparent, opt-in data policy.** No tracking identifiers, no training on user data, local history by default, and an open-source core to make the privacy claims auditable.
5. **Streaming partial results.** Wispr appears to insert text only at the end of a dictation (not confirmed). Live partial text, or a preview overlay, could feel faster.
6. **Pricing wedge.** Wispr charges $12–15/mo for Pro, and Command Mode is Pro-only. A local-first app can offer unlimited free dictation and charge for cloud features, sync or team features.
7. **Areas to avoid competing on early:** Notetaker or meeting features, enterprise compliance (SOC 2, HIPAA, SCIM) and custom ASR model training. These are capital-intensive moats for Wispr ($81M raised, an in-house research lab).

---

## Sources

All retrieved 2026-12-08.

**First-party: wisprflow.ai**
- Home: https://wisprflow.ai/
- Pricing: https://wisprflow.ai/pricing
- Developers: https://wisprflow.ai/developers
- Data Controls (last updated Aug 18, 2026): https://wisprflow.ai/data-controls
- What's new (changelog): https://wisprflow.ai/whats-new
- Canto-2 research post (Nov 23, 2026): https://wisprflow.ai/canto-2
- About: https://wisprflow.ai/about
- Funding announcement (Nov 20, 2025): https://wisprflow.ai/new-funding
- Microphones guide: https://wisprflow.ai/microphones

**First-party: Help Center (docs.wisprflow.ai)**
- Supported devices and system requirements: https://docs.wisprflow.ai/articles/1036674442-supported-devices-and-system-requirements
- Use Flow hands-free: https://docs.wisprflow.ai/articles/6391241694-use-flow-hands-free
- How to use Command Mode: https://docs.wisprflow.ai/articles/4816967992-how-to-use-command-mode
- Smart Formatting and Backtrack: https://docs.wisprflow.ai/articles/5373093536-how-do-i-use-smart-formatting-and-backtrack
- Use Flow with Cursor, VS Code, and other IDEs: https://docs.wisprflow.ai/articles/6434410694-use-flow-with-cursor-vs-code-and-other-ides
- How to set up Flow Styles: https://docs.wisprflow.ai/articles/2368263928-how-to-setup-flow-styles
- Auto Cleanup: https://docs.wisprflow.ai/articles/4283510616-auto-cleanup-control-how-much-flow-edits-your-dictation-beta
- Dictionary: https://docs.wisprflow.ai/articles/4052411709-teach-flow-your-words-with-the-dictionary
- Snippets: https://docs.wisprflow.ai/articles/5784437944-create-and-use-snippets
- Multiple languages: https://docs.wisprflow.ai/articles/3191899797-use-flow-with-multiple-languages
- Transforms and custom prompts: https://docs.wisprflow.ai/articles/8068950331-how-to-use-transforms-beta
- Security and privacy overview: https://docs.wisprflow.ai/articles/3467817258-security-and-compliance-faq
- Linux, WSL and terminals: https://docs.wisprflow.ai/articles/6478598909-using-flow-with-linux-wsl-and-terminal-applications
- Collection indexes:
  - https://docs.wisprflow.ai/collections/7303194563-using_wispr_flow
  - https://docs.wisprflow.ai/collections/2654500357-getting_started-1
  - https://docs.wisprflow.ai/collections/5686269587-known_issues

**First-party: Trust Center**
- https://trust.wispr.ai/ (subprocessor list dated Oct 29, 2026)

**First-party store listings**
- Apple App Store (iOS): https://apps.apple.com/us/app/wispr-flow/id6497229487
- Google Play: https://play.google.com/store/apps/details?id=com.wispr.flowapp (via Firecrawl play-google-com provider)

**Secondary (labelled where used)**
- TechCrunch, "Wispr Flow raises $30M from Menlo Ventures…" (Jun 24, 2025): https://techcrunch.com/2025/06/24/wispr-flow-raises-30m-from-menlo-ventures-for-its-ai-powered-dictation-app/
- PR Newswire, "Wispr Raises $25M To Build Its Voice Operating System": https://www.prnewswire.com/news-releases/wispr-raises-25m-to-build-its-voice-operating-system-302621858.html
