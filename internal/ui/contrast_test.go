package ui

import (
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
)

// Test-only helpers: WCAG 2.2 contrast between two hex colours and the
// no-emoji check, used by the palette, theme, glyph and icon tests.

// emojiRe matches emoji and dingbat pictographs. Arrows (U+2190-21FF) and box
// drawing are legitimate typographic notation and stay allowed.
var emojiRe = regexp.MustCompile(`[\x{1F000}-\x{1FAFF}\x{2600}-\x{26FF}\x{2700}-\x{27BF}\x{2B00}-\x{2BFF}\x{FE0F}\x{20E3}]`)

// hasEmoji reports whether text holds an emoji or pictograph.
func hasEmoji(text string) bool { return emojiRe.MatchString(text) }

// parseHex reads "#rgb", "#rrggbb" or the same without the hash.
func parseHex(s string) ([3]int, error) {
	h := strings.TrimLeft(strings.TrimSpace(s), "#")
	if len(h) == 3 {
		h = string([]byte{h[0], h[0], h[1], h[1], h[2], h[2]})
	}
	var rgb [3]int
	if len(h) != 6 {
		return rgb, fmt.Errorf("bad hex: %q", h)
	}
	for i := range rgb {
		v, err := strconv.ParseUint(h[i*2:i*2+2], 16, 8)
		if err != nil {
			return rgb, fmt.Errorf("bad hex: %q", h)
		}
		rgb[i] = int(v)
	}
	return rgb, nil
}

func lin(c int) float64 {
	f := float64(c) / 255
	if f <= 0.03928 {
		return f / 12.92
	}
	return math.Pow((f+0.055)/1.055, 2.4)
}

func luminance(rgb [3]int) float64 {
	return 0.2126*lin(rgb[0]) + 0.7152*lin(rgb[1]) + 0.0722*lin(rgb[2])
}

// contrastRatio is the WCAG 2.2 contrast ratio between two hex colours.
func contrastRatio(fg, bg string) (float64, error) {
	a, err := parseHex(fg)
	if err != nil {
		return 0, err
	}
	b, err := parseHex(bg)
	if err != nil {
		return 0, err
	}
	l1, l2 := luminance(a), luminance(b)
	return (math.Max(l1, l2) + 0.05) / (math.Min(l1, l2) + 0.05), nil
}
