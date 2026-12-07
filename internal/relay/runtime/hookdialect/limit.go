package hookdialect

import (
	"bytes"
	"strconv"
)

// The early trigger of a runtime is one top-level TOML key in its config. aval
// marks the line it writes with a trailing comment, so ownership needs no
// state file: a marked line is aval's, any other line with the key is the
// user's and is never touched.
const (
	limitKey    = "model_auto_compact_token_limit"
	limitMarker = "# aval-relay"
)

// LimitState says who owns the early-trigger key of a runtime's config.
type LimitState int

const (
	LimitAbsent LimitState = iota // no top-level key
	LimitOurs                     // the line aval wrote
	LimitUser                     // a key aval did not write
)

// findLimit finds the top-level line holding the key: its index among lines,
// or -1. A key under a [table] belongs to that table and does not count.
func findLimit(lines [][]byte) int {
	for i, l := range lines {
		t := bytes.TrimSpace(l)
		if bytes.HasPrefix(t, []byte("[")) {
			return -1
		}
		if rest, ok := bytes.CutPrefix(t, []byte(limitKey)); ok && bytes.HasPrefix(bytes.TrimSpace(rest), []byte("=")) {
			return i
		}
	}
	return -1
}

func isOurs(line []byte) bool {
	return bytes.HasSuffix(bytes.TrimRight(line, " \t\r"), []byte(limitMarker))
}

// LimitOf reports who owns the early-trigger key in data.
func (d Dialect) LimitOf(data []byte) LimitState {
	lines := bytes.Split(data, []byte("\n"))
	switch i := findLimit(lines); {
	case i < 0:
		return LimitAbsent
	case isOurs(lines[i]):
		return LimitOurs
	}
	return LimitUser
}

// SetLimit returns data with aval's limit line set to value, put first so it
// is top-level. A key the user wrote is left as it is and reported.
func (d Dialect) SetLimit(data []byte, value int) ([]byte, LimitState) {
	lines := bytes.Split(data, []byte("\n"))
	line := []byte(limitKey + " = " + strconv.Itoa(value) + " " + limitMarker)
	switch i := findLimit(lines); {
	case i < 0:
		return append(append(line, '\n'), data...), LimitAbsent
	case isOurs(lines[i]):
		lines[i] = line
		return bytes.Join(lines, []byte("\n")), LimitOurs
	}
	return data, LimitUser
}

// ClearLimit returns data without the line aval wrote; anything else stays.
func (d Dialect) ClearLimit(data []byte) []byte {
	lines := bytes.Split(data, []byte("\n"))
	i := findLimit(lines)
	if i < 0 || !isOurs(lines[i]) {
		return data
	}
	return bytes.Join(append(lines[:i], lines[i+1:]...), []byte("\n"))
}
