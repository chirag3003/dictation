package guard

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/chirag3003/dictation/internal/cleanup/eval"
)

var (
	flag       = regexp.MustCompile(`(?i)\bdouble dash ([a-z][\w-]*)`)
	symbol     = regexp.MustCompile(`(?i)\b(\w+) (dot|slash|underscore|dash) \b`)
	identifier = regexp.MustCompile(`^(?:--?[\w-]+|[\w./-]+[/_][\w./-]+|[\w-]+\.[\w.-]+|[a-z]\w*[A-Z]\w*)$`)
	digits     = regexp.MustCompile(`\pN+(?:[.,:]\pN+)*`)
	numberWord = regexp.MustCompile(`(?i)\b(zero|one|two|three|four|five|six|seven|eight|nine|ten|eleven|twelve)\b`)
)

var numbers = strings.Fields("zero one two three four five six seven eight nine ten eleven twelve")

// Canonicalize only for comparison; keep the model's choice of notation.
func numeric(text string) string {
	return numberWord.ReplaceAllStringFunc(text, func(s string) string {
		return strconv.Itoa(slices.Index(numbers, strings.ToLower(s)))
	})
}

// Catch answers that echo a phrase from the request before copying the
// request verbatim. A set-of-words guard alone cannot detect those.
func repeatedBlock(in, out string) bool {
	if !strings.Contains(out, "\n\n") {
		return false
	}
	in, out = strings.ToLower(in), strings.ToLower(out)
	for _, block := range strings.Split(out, "\n\n") {
		phrase := strings.TrimFunc(block, unicode.IsPunct)
		if len(strings.Fields(phrase)) < 2 {
			continue
		}
		if count := strings.Count(out, phrase); count > 1 && count > strings.Count(in, phrase) {
			return true
		}
	}
	return false
}

// Small models occasionally prepend a whole example to a short dictation,
// even across languages that use the same script. Check the actual turns.
func copiedExample(in, out string, msgs []eval.Message) bool {
	out = strings.ToLower(out)
	in = strings.ToLower(in)
	for i, msg := range msgs {
		if msg.Role != "assistant" {
			continue
		}
		example := strings.ToLower(strings.TrimSpace(msg.Content))
		if len(strings.Fields(example)) < 3 || !strings.Contains(out, example) || strings.Contains(in, example) {
			continue
		}
		// An exact response to the demonstrated input is intentional.
		if out != example || eval.Divergence(in, msgs[i-1].Content) > DefaultMaxDivergence && eval.Divergence(in, example) > DefaultMaxDivergence {
			return true
		}
	}
	return false
}

// Compare spoken technical names against their written equivalents. Do not
// replace individual mentions of a symbol, or change the fallback transcript.
func technical(s string) string {
	s = flag.ReplaceAllString(s, "--$1")
	return symbol.ReplaceAllStringFunc(s, func(match string) string {
		left, mark, _ := strings.Cut(match, " ")
		switch strings.ToLower(left) {
		case "a", "an", "the", "this", "that", "with", "by", "use", "add", "remove", "replace", "trailing", "leading", "forward", "back":
			return match
		}
		switch strings.ToLower(mark) {
		case "dot ":
			return left + "."
		case "slash ":
			return left + "/"
		case "underscore ":
			return left + "_"
		default:
			return left + "-"
		}
	})
}

func identifiers(text string) []string {
	var ids []string
	for _, field := range strings.Fields(text) {
		w := strings.Trim(field, "`\"'(),:;!?")
		w = strings.TrimSuffix(w, ".")
		if identifier.MatchString(w) {
			ids = append(ids, w)
		}
	}
	return ids
}

// These edits cost little under word divergence but can reverse a request.
// Keep the sequence, not just set membership: two negations matter.
func protected(text string) []string {
	var out []string
	for _, word := range strings.Fields(strings.ToLower(text)) {
		w := strings.TrimFunc(word, unicode.IsPunct)
		switch w {
		case "not", "cannot", "can't", "won't":
			out = append(out, "not")
		case "no", "never", "without", "unless", "only", "might", "maybe", "probably", "or":
			out = append(out, w)
		default:
			if strings.HasSuffix(w, "n't") || strings.HasSuffix(w, "n’t") {
				out = append(out, "not")
			}
		}
	}
	return out
}

func changedFacts(in, out string) bool {
	if in == out {
		return false
	}
	return !slices.Equal(protected(in), protected(out)) ||
		!slices.Equal(digits.FindAllString(in, -1), digits.FindAllString(out, -1))
}
