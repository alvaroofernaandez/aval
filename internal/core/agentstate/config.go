package agentstate

import (
	"bufio"
	"io"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Config is notify.toml: sounds and do-not-disturb hours.
type Config struct {
	Sound        bool   // play a sound; off by default
	BlockedSound string // sound name for an agent waiting for permission
	DoneSound    string // sound name for an agent that finished
	dndStart     int    // minutes after midnight
	dndEnd       int
	hasDND       bool
}

// KeyError is a notify.toml entry that failed validation; Key names it.
type KeyError struct {
	Key    string
	Reason string
}

func (e *KeyError) Error() string { return "notify.toml: " + e.Key + ": " + e.Reason }

// DefaultConfig is the config of a missing notify.toml: no sound, no quiet hours.
func DefaultConfig() Config { return Config{BlockedSound: "Ping", DoneSound: "Glass"} }

// soundName is what a sound may be called: it ends up in a file name or a
// command argument, so it has no path separator and no leading dash.
var soundName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*$`)

// ParseConfig reads and validates a notify.toml: the tables [sound]
// (enabled, blocked, done) and [dnd] (start, end as "HH:MM"). A missing key
// keeps its default; an unknown or invalid one is a *KeyError naming it.
func ParseConfig(r io.Reader) (Config, error) {
	c := DefaultConfig()
	var table, start, end string
	sc := bufio.NewScanner(r)
	for sc.Scan() {
		line := strings.TrimSpace(stripComment(sc.Text()))
		if line == "" {
			continue
		}
		if name, ok := strings.CutPrefix(line, "["); ok {
			table = strings.TrimSuffix(name, "]")
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		k, v = strings.TrimSpace(k), strings.TrimSpace(v)
		if table == "" {
			return c, &KeyError{Key: k, Reason: "a key belongs in a [sound] or [dnd] table"}
		}
		if !ok {
			return c, &KeyError{Key: table, Reason: "expected key = value"}
		}
		key := table + "." + k
		if err := c.set(key, v); err != nil {
			return c, err
		}
		switch key {
		case "dnd.start":
			start = v
		case "dnd.end":
			end = v
		}
	}
	if err := sc.Err(); err != nil {
		return c, err
	}
	switch {
	case start != "" && end == "":
		return c, &KeyError{Key: "dnd.end", Reason: "dnd.start needs an end"}
	case end != "" && start == "":
		return c, &KeyError{Key: "dnd.start", Reason: "dnd.end needs a start"}
	}
	c.hasDND = start != ""
	return c, nil
}

// set stores the value v of the key "table.name"; a failure is a *KeyError.
func (c *Config) set(key, v string) error {
	var err error
	switch key {
	case "sound.enabled":
		c.Sound, err = parseBool(v)
	case "sound.blocked":
		c.BlockedSound, err = parseSound(v)
	case "sound.done":
		c.DoneSound, err = parseSound(v)
	case "dnd.start":
		c.dndStart, err = parseClock(v)
	case "dnd.end":
		c.dndEnd, err = parseClock(v)
	default:
		return &KeyError{Key: key, Reason: "unknown key"}
	}
	if err != nil {
		return &KeyError{Key: key, Reason: err.Error()}
	}
	return nil
}

// stripComment drops a # comment that is not inside a quoted string.
func stripComment(s string) string {
	in := false
	for i, r := range s {
		switch {
		case r == '"':
			in = !in
		case r == '#' && !in:
			return s[:i]
		}
	}
	return s
}

type valueError string

func (e valueError) Error() string { return string(e) }

func parseBool(v string) (bool, error) {
	switch v {
	case "true":
		return true, nil
	case "false":
		return false, nil
	}
	return false, valueError("expected true or false")
}

func parseString(v string) (string, error) {
	s, err := strconv.Unquote(v)
	if err != nil || !strings.HasPrefix(v, `"`) {
		return "", valueError(`expected a "quoted string"`)
	}
	return s, nil
}

func parseSound(v string) (string, error) {
	s, err := parseString(v)
	if err != nil {
		return "", err
	}
	if !soundName.MatchString(s) {
		return "", valueError("a sound name is letters, digits, dot, dash and underscore")
	}
	return s, nil
}

func parseClock(v string) (int, error) {
	s, err := parseString(v)
	if err != nil {
		return 0, err
	}
	t, err := time.Parse("15:04", s)
	if err != nil {
		return 0, valueError(`expected a time like "22:30"`)
	}
	return t.Hour()*60 + t.Minute(), nil
}

// Quiet reports whether now is inside the do-not-disturb hours, which may
// run past midnight. The start is inside, the end is not.
func (c Config) Quiet(now time.Time) bool {
	if !c.hasDND {
		return false
	}
	m := now.Hour()*60 + now.Minute()
	if c.dndStart <= c.dndEnd {
		return m >= c.dndStart && m < c.dndEnd
	}
	return m >= c.dndStart || m < c.dndEnd
}
