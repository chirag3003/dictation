package stt

import (
	"bufio"
	"fmt"
	"os"
	"strconv"
	"strings"
)

// Hotword is a Personal dictionary entry passed to the recognizer: a word
// or phrase to favour, with a boost (zero means the default).
type Hotword struct {
	Phrase string
	Boost  float64
}

// DefaultHotwordBoost is the boost used for hotwords without one.
const DefaultHotwordBoost = 1.5

// hotwordsBuf encodes hotwords as sherpa-onnx expects them without a BPE
// model: one hotword per line, as space-separated tokens from tokensPath,
// then an optional " :boost". Each word is split greedily into the longest
// tokens, starting with the word-boundary token "▁"; phrases that cannot be
// tokenized are skipped and returned.
func hotwordsBuf(tokensPath string, hws []Hotword) (buf string, skipped []string, err error) {
	f, err := os.Open(tokensPath)
	if err != nil {
		return "", nil, err
	}
	defer f.Close()
	vocab := map[string]bool{}
	longest := 0
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		if tok, _, ok := strings.Cut(sc.Text(), " "); ok && tok != "" {
			vocab[tok] = true
			longest = max(longest, len(tok))
		}
	}
	if err := sc.Err(); err != nil {
		return "", nil, fmt.Errorf("stt: reading %s: %w", tokensPath, err)
	}

	var b strings.Builder
	for _, hw := range hws {
		var toks []string
		ok := len(strings.Fields(hw.Phrase)) > 0
		for _, w := range strings.Fields(hw.Phrase) {
			s := "▁" + w
			for s != "" && ok {
				n := min(len(s), longest)
				for ; n > 0 && !vocab[s[:n]]; n-- {
				}
				if n == 0 {
					ok = false
					break
				}
				toks = append(toks, s[:n])
				s = s[n:]
			}
		}
		if !ok {
			skipped = append(skipped, hw.Phrase)
			continue
		}
		b.WriteString(strings.Join(toks, " "))
		if hw.Boost != 0 {
			b.WriteString(" :" + strconv.FormatFloat(hw.Boost, 'g', -1, 64))
		}
		b.WriteString("\n")
	}
	return b.String(), skipped, nil
}
