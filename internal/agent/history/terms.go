package history

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

const (
	// maxTerms bounds the terms kept per session.
	maxTerms = 200
	// maxPrompt bounds the first prompt kept as the excerpt, in runes.
	maxPrompt = 120
	minTerm   = 2
)

// skipPrompt is true for text that is not something the person typed: the
// command and caveat wrappers Claude Code stores as user messages.
func skipPrompt(text string) bool {
	t := strings.TrimSpace(text)
	return t == "" || strings.HasPrefix(t, "<") || strings.HasPrefix(t, "Caveat:")
}

// shorten collapses whitespace and cuts the text to maxPrompt runes.
func shorten(text string) string {
	s := strings.Join(strings.Fields(text), " ")
	if utf8.RuneCountInString(s) <= maxPrompt {
		return s
	}
	return string([]rune(s)[:maxPrompt]) + "…"
}

// tokens are the lowercase words of s, at least minTerm runes long.
func tokens(s string) []string {
	words := strings.FieldsFunc(strings.ToLower(s), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	})
	out := words[:0]
	for _, w := range words {
		if utf8.RuneCountInString(w) >= minTerm {
			out = append(out, w)
		}
	}
	return out
}

// addTerms appends the words of text not seen yet, up to maxTerms.
func addTerms(terms []string, seen map[string]bool, text string) []string {
	for _, w := range tokens(text) {
		if len(terms) >= maxTerms {
			break
		}
		if !seen[w] {
			seen[w] = true
			terms = append(terms, w)
		}
	}
	return terms
}

// isSubsequence is true when the runes of q appear in t in order.
func isSubsequence(q, t string) bool {
	qr := []rune(q)
	i := 0
	for _, r := range t {
		if i < len(qr) && r == qr[i] {
			i++
		}
	}
	return i == len(qr)
}

// oneEdit is true when a and b differ by exactly one insertion, deletion,
// substitution or swap of two adjacent characters.
func oneEdit(a, b string) bool {
	if a == b {
		return false
	}
	ar, br := []rune(a), []rune(b)
	if len(ar) < len(br) {
		ar, br = br, ar
	}
	if len(ar)-len(br) > 1 {
		return false
	}
	i := 0
	for i < len(br) && ar[i] == br[i] {
		i++
	}
	if len(ar) > len(br) {
		return sameRunes(ar[i+1:], br[i:])
	}
	if i+1 < len(br) && ar[i] == br[i+1] && ar[i+1] == br[i] && sameRunes(ar[i+2:], br[i+2:]) {
		return true
	}
	return sameRunes(ar[i+1:], br[i+1:])
}

func sameRunes(a, b []rune) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
