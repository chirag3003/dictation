package format

import (
	"fmt"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

// sizes are paragraph sizes, in words: a body shorter than minBody stays
// one paragraph; a paragraph closes at a topic shift once it has shiftAt
// words, before a sentence that would take it past maxPara once it has
// fullAt, and in any case at closeAt. A last paragraph shorter than
// minLast joins the one before.
type sizes struct{ minBody, shiftAt, fullAt, maxPara, closeAt, minLast int }

var (
	// letter is for messages: paragraphs of about 30 to 70 words.
	letter = sizes{minBody: 60, shiftAt: 30, fullAt: 40, maxPara: 90, closeAt: 70, minLast: 15}
	// post is for social posts, read on a phone: a sentence or two each.
	post = sizes{minBody: 20, shiftAt: 8, fullAt: 15, maxPara: 35, closeAt: 25, minLast: 6}
)

// Text after a greeting or before a sign-off must have this many words
// for them to get lines of their own.
const minMessage = 12

// Paragraphs lays out a long message: a greeting ("Hi Sam,") and a named
// sign-off ("Best, Priya") on lines of their own, and the body in
// paragraphs of about 30 to 70 words, starting a new one where a sentence
// opens with a topic shift ("Now,", "Also,"). Explicit enumerations can
// become lists, including when the model falls back to rules-only text.
// Text with a list, or too short to need it, is returned unchanged; text
// the model already gave lines only has its long blocks split.
func Paragraphs(text string) string {
	return paragraphs(text, minMessage)
}

// Email keeps a dictated greeting and closing separate even in a short reply.
func Email(text string) string {
	// A model may put only the name on a new line, leaving the
	// closing attached to the last body sentence.
	if i := strings.LastIndexByte(text, '\n'); i > 0 && text[i-1] == ',' {
		prefix := text[:i]
		if j := strings.LastIndexAny(prefix, ".!?"); j >= 0 && !strings.Contains(prefix[j:], "\n") {
			end := strings.TrimSpace(prefix[j+1:]) + " " + text[i+1:]
			if namedSignOff.MatchString(end) {
				text = prefix[:j+1] + "\n\n" + strings.TrimSpace(prefix[j+1:]) + text[i:]
			}
		}
	}
	return paragraphs(text, 1)
}

// Tasks only supplies missing markers when the model has already separated
// the tasks. Do not turn multi-paragraph text or existing lists into bullets.
func Tasks(text string) string {
	t := strings.TrimSpace(text)
	if !strings.Contains(t, "\n") {
		return Chat(t)
	}
	if hasList(t) || strings.Contains(t, "\n\n") || strings.Contains(t, ":\n") {
		return text
	}
	return "- " + strings.ReplaceAll(t, "\n", "\n- ")
}

// Chat drops a sentence-ending period but preserves ellipses and abbreviations.
func Chat(text string) string {
	if !strings.HasSuffix(text, ".") || strings.HasSuffix(text, "..") {
		return text
	}
	last := text[strings.LastIndex(text, " ")+1:]
	if !endsSentence(last) || strings.Count(last, ".") > 1 {
		return text
	}
	return strings.TrimSuffix(text, ".")
}

func paragraphs(text string, minWords int) string {
	t := strings.TrimSpace(text)
	if t == "" || hasList(t) {
		return text
	}
	if steps := numberedSteps(t); steps != "" {
		return steps
	}
	var blocks []string
	if strings.Contains(t, "\n") {
		blocks = messageBlocks(regexp.MustCompile(`\n\s*\n`).Split(t, -1), minWords)
	} else {
		blocks = messageBlocks([]string{t}, minWords)
	}
	for i, b := range blocks {
		blocks[i] = bullets(b)
	}
	if out := strings.Join(blocks, "\n\n"); out != t {
		return out
	}
	return text
}

// Recover explicit, consecutive step markers when the model leaves a
// procedure inline. Require three multi-word steps to avoid "first class",
// "second chance", and other ordinary uses of ordinals.
var ordinal = regexp.MustCompile(`(?i)\b(first|second|third|fourth|fifth|sixth|seventh|eighth|ninth|tenth)\b`)

func numberedSteps(text string) string {
	if len(text) < 6 || !strings.EqualFold(text[:5], "first") || (text[5] != ' ' && text[5] != ',') {
		return ""
	}
	matches := ordinal.FindAllStringIndex(text, -1)
	order := []string{"first", "second", "third", "fourth", "fifth", "sixth", "seventh", "eighth", "ninth", "tenth"}
	if len(matches) < 3 || len(matches) > len(order) {
		return ""
	}
	var lines []string
	for i, m := range matches {
		if !strings.EqualFold(text[m[0]:m[1]], order[i]) {
			return ""
		}
		end := len(text)
		if i+1 < len(matches) {
			end = matches[i+1][0]
		}
		step := strings.Trim(strings.TrimSpace(text[m[1]:end]), " ,;.")
		if len(strings.Fields(step)) < 2 || strings.ContainsAny(step, "?!:\n") {
			return ""
		}
		lines = append(lines, fmt.Sprintf("%d. %s.", i+1, capitalize(step)))
	}
	return strings.Join(lines, "\n")
}

// messageBlocks lays out a message given as blocks: one for text the
// model left on one line, or the blocks it chose. A greeting opening the
// first block and a sign-off ending the last get blocks of their own, and
// long one-line blocks are split; blocks of several lines (an address, a
// sign-off the model laid out) are kept as they are.
func messageBlocks(blocks []string, minWords int) []string {
	orig := blocks
	if first := blocks[0]; !strings.Contains(first, "\n") {
		if greeting, rest := splitGreeting(sentences(first)); greeting != "" && wordCount(rest) > 0 {
			blocks = append([]string{greeting, strings.Join(rest, " ")}, blocks[1:]...)
		}
	}
	var signOff string
	if last := blocks[len(blocks)-1]; !strings.Contains(last, "\n") {
		var rest []string
		if signOff, rest = splitSignOff(sentences(last)); signOff != "" {
			blocks = append(blocks[:len(blocks)-1:len(blocks)-1], strings.Join(rest, " "))
		}
	}
	greeting := len(blocks) > 1 && isGreeting(blocks[0])
	body := blocks
	if greeting {
		body = blocks[1:]
	}
	if wordCount(body) < minWords {
		return orig // too short to need a greeting and sign-off of their own
	}
	var out []string
	if greeting {
		out = append(out, blocks[0])
	}
	for _, b := range body {
		switch {
		case strings.TrimSpace(b) == "":
		case strings.Contains(b, "\n"):
			out = append(out, b)
		default:
			out = append(out, join(group(sentences(b), letter)))
		}
	}
	if signOff != "" {
		out = append(out, signOff)
	}
	return out
}

// PostParagraphs lays out a social post: paragraphs of a sentence or two,
// breaking where a sentence opens with a topic shift, as posts are read on
// a phone. Like Paragraphs it only moves whitespace, and returns a list, a
// one-liner or text that needs nothing unchanged.
func PostParagraphs(text string) string {
	t := strings.TrimSpace(text)
	if t == "" || hasList(t) {
		return text
	}
	if strings.Contains(t, "\n") {
		return splitBlocks(text, t, post)
	}
	paras := group(sentences(t), post)
	if len(paras) < 2 {
		return text
	}
	return join(paras)
}

func join(paras [][]string) string {
	out := make([]string, len(paras))
	for i, p := range paras {
		out[i] = strings.Join(p, " ")
	}
	return strings.Join(out, "\n\n")
}

func hasList(t string) bool {
	for _, l := range strings.Split(t, "\n") {
		if kind, _ := item(l); kind != "" {
			return true
		}
	}
	return false
}

// splitBlocks splits each long one-line block of t into paragraphs, and
// returns text unchanged when none needs it.
func splitBlocks(text, t string, sz sizes) string {
	blocks := regexp.MustCompile(`\n\s*\n`).Split(t, -1)
	changed := false
	for i, b := range blocks {
		if strings.Contains(b, "\n") {
			continue // a sign-off, an address: lines the model chose
		}
		paras := group(sentences(b), sz)
		if len(paras) < 2 {
			continue
		}
		blocks[i], changed = join(paras), true
	}
	if !changed {
		return text
	}
	return strings.Join(blocks, "\n\n")
}

var abbreviations = map[string]bool{
	"mr": true, "mrs": true, "ms": true, "dr": true, "prof": true, "st": true, "vs": true,
	"etc": true, "e.g": true, "i.e": true, "jr": true, "sr": true, "inc": true, "ltd": true,
	"co": true, "no": true, "approx": true, "dept": true, "fig": true, "a.m": true, "p.m": true,
}

// sentences splits text after ., ? or ! followed by a space and a capital
// letter, digit or quote, but not after an abbreviation or an initial.
func sentences(text string) []string {
	words := strings.Fields(text)
	var out []string
	start := 0
	for i, w := range words {
		if i+1 < len(words) && endsSentence(w) && opensSentence(words[i+1]) {
			out = append(out, strings.Join(words[start:i+1], " "))
			start = i + 1
		}
	}
	if start < len(words) {
		out = append(out, strings.Join(words[start:], " "))
	}
	return out
}

func endsSentence(w string) bool {
	w = strings.TrimRight(w, `"')’”`)
	if strings.HasSuffix(w, "?") || strings.HasSuffix(w, "!") {
		return true
	}
	if !strings.HasSuffix(w, ".") {
		return false
	}
	stem := strings.ToLower(strings.TrimSuffix(w, "."))
	if utf8.RuneCountInString(stem) == 1 || abbreviations[stem] {
		return false // an initial ("J.") or "Dr.", "e.g."
	}
	return true
}

func opensSentence(w string) bool {
	r, _ := utf8.DecodeRuneInString(strings.TrimLeft(w, `"'(‘“`))
	return unicode.IsUpper(r) || unicode.IsDigit(r)
}

var greetingWords = regexp.MustCompile(`(?i)^(hi|hello|hey|dear|greetings|good (morning|afternoon|evening))\b`)

// splitGreeting takes a greeting off the first sentence: up to its first
// comma within a few words ("Hi Sam, thanks..."), or the whole sentence
// when it is short ("Hi Sam."). The rest of the sentence is capitalized.
func isGreeting(b string) bool {
	return greetingWords.MatchString(b) && strings.HasSuffix(b, ",") && len(strings.Fields(b)) <= 5
}

// listSentence is a sentence that ends in an inline list after a colon:
// "Bring three things: the laptop, the charger and the slides."
var (
	listSentence = regexp.MustCompile(`^(.+?:)\s+(.+?)\.?$`)
	itemSep      = regexp.MustCompile(`\s*,\s*(?:and\s+)?|\s+and\s+`)
	alternative  = regexp.MustCompile(`(?i)\bor\b`)
)

// Items in a list are short: a list of clauses is prose.
const (
	minItems    = 2
	maxItems    = 8
	maxItemWord = 6
)

// bullets turns an inline list after a colon at the end of one of a
// block's sentences into bullet points, splitting the block around it.
// The 2B model does this for a short Dictation, but not reliably in a
// long one.
func bullets(block string) string {
	if strings.Contains(block, "\n") {
		return block
	}
	sents := sentences(block)
	for i, s := range sents {
		m := listSentence.FindStringSubmatch(s)
		if m == nil || alternative.MatchString(m[2]) {
			continue
		}
		items := itemSep.Split(m[2], -1)
		if len(items) < minItems || len(items) > maxItems {
			continue
		}
		ok := true
		for _, it := range items {
			if n := len(strings.Fields(it)); n == 0 || n > maxItemWord || strings.ContainsAny(it, "?!;:") {
				ok = false
			}
		}
		if !ok {
			continue
		}
		var out []string
		out = append(out, strings.Join(append(append([]string(nil), sents[:i]...), m[1]), " "))
		out = append(out, "- "+strings.Join(items, "\n- "))
		if rest := sents[i+1:]; len(rest) > 0 {
			out = append(out, bullets(strings.Join(rest, " ")))
		}
		return strings.Join(out, "\n\n")
	}
	return block
}

func splitGreeting(sents []string) (string, []string) {
	if len(sents) == 0 || !greetingWords.MatchString(sents[0]) {
		return "", sents
	}
	words := strings.Fields(sents[0])
	for i, w := range words[:min(len(words), 5)] {
		if strings.HasSuffix(w, ",") {
			rest := strings.Join(words[i+1:], " ")
			out := append([]string(nil), sents[1:]...)
			if rest != "" {
				out = append([]string{capitalize(rest)}, out...)
			}
			return strings.Join(words[:i+1], " "), out
		}
	}
	if len(words) <= 4 {
		return strings.TrimSuffix(sents[0], ".") + ",", sents[1:]
	}
	return "", sents
}

var (
	namedSignOff = regexp.MustCompile(`(?i)^(best regards|kind regards|warm regards|regards|best wishes|best|thanks|thank you|many thanks|cheers|sincerely|yours truly|take care|talk soon)[,.!]?\s+` +
		`(?-i)(\p{Lu}[\p{L}'’-]*(?:\s+\p{Lu}[\p{L}'’-]*){0,2})[.!]?$`)
	// runOnSignOff is a sign-off dictated without a pause, so it ends
	// the last sentence: "... the start date regards Chirag."
	runOnSignOff = regexp.MustCompile(`(?i)[\s,]+(best regards|kind regards|warm regards|regards|best wishes|sincerely|cheers)[,.]?\s+` +
		`(?-i)(\p{Lu}[\p{L}'’-]*(?:\s+\p{Lu}[\p{L}'’-]*){0,2})[.!]?$`)
	bareSignOff = regexp.MustCompile(`(?i)^(best regards|kind regards|warm regards|regards|best wishes|sincerely)[,.!]?$`)
)

// splitSignOff takes a sign-off off the last sentence: "Best, Priya."
// becomes "Best,\nPriya"; "Kind regards." becomes "Kind regards,". A bare
// "Thanks." is left alone: it is as likely the end of a sentence. A
// sign-off run into the last sentence ("... date regards Chirag.") is
// taken off it too, and the sentence closed.
func splitSignOff(sents []string) (string, []string) {
	if len(sents) == 0 {
		return "", sents
	}
	last := sents[len(sents)-1]
	if m := namedSignOff.FindStringSubmatch(last); m != nil {
		phrase := strings.TrimRight(last[:len(m[1])], ",.!")
		return phrase + ",\n" + m[2], sents[:len(sents)-1]
	}
	if m := runOnSignOff.FindStringSubmatchIndex(last); m != nil {
		phrase := capitalize(strings.ToLower(last[m[2]:m[3]]))
		rest := sents[: len(sents)-1 : len(sents)-1]
		return phrase + ",\n" + last[m[4]:m[5]], append(rest, last[:m[0]]+".")
	}
	if bareSignOff.MatchString(last) {
		return strings.TrimRight(last, ",.!") + ",", sents[:len(sents)-1]
	}
	return "", sents
}

var shiftWords = regexp.MustCompile(`(?i)^(so|now|also|anyway|anyways|however|next|then|finally|first|firstly|second|secondly|third|thirdly|lastly|additionally|besides|meanwhile|overall|regarding|separately|otherwise|plus|another|on the other hand|in addition|that said|by the way|moving on|one more thing|on another note|as for|in short|to summarize|to sum up|apart from that|other than that)\b`)

// group packs sentences into paragraphs of sizes sz.
func group(sents []string, sz sizes) [][]string {
	if wordCount(sents) < sz.minBody {
		return [][]string{sents}
	}
	var paras [][]string
	var cur []string
	n := 0
	for _, s := range sents {
		w := len(strings.Fields(s))
		if len(cur) > 0 && (n >= sz.closeAt || n >= sz.shiftAt && shiftWords.MatchString(s) || n >= sz.fullAt && n+w > sz.maxPara) {
			paras = append(paras, cur)
			cur, n = nil, 0
		}
		cur = append(cur, s)
		n += w
	}
	if len(cur) > 0 {
		if len(paras) > 0 && n < sz.minLast {
			paras[len(paras)-1] = append(paras[len(paras)-1], cur...)
		} else {
			paras = append(paras, cur)
		}
	}
	return paras
}

func wordCount(sents []string) int {
	n := 0
	for _, s := range sents {
		n += len(strings.Fields(s))
	}
	return n
}

func capitalize(s string) string {
	r, size := utf8.DecodeRuneInString(s)
	return string(unicode.ToUpper(r)) + s[size:]
}
