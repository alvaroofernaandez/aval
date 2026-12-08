// Package manifest reads install.manifest, the single source of truth for
// what this repository installs and where.
//
// tests/manifest_test.go fails the build if the installer ever disagrees with
// the file about what gets installed.
package manifest

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
)

// Platform says where a group applies.
type Platform int

const (
	// PlatformUnix is macOS and Linux — and Windows only by way of WSL.
	PlatformUnix Platform = iota
	// PlatformAll additionally covers Windows natively.
	PlatformAll
)

func (p Platform) String() string {
	if p == PlatformAll {
		return "all"
	}
	return "unix"
}

// Entry is one thing to install: a path in the repo, and where it goes
// relative to the user's home directory.
type Entry struct {
	Source string
	Dest   string
}

// Group is a set of entries the user can choose to install or skip.
type Group struct {
	ID        string
	Label     string
	Detail    string
	Platforms Platform

	Entries []Entry

	// FanoutSource names a directory whose every child is installed into each
	// of FanoutDests. Skills work this way so that adding one needs no manifest
	// edit at all.
	FanoutSource string
	FanoutDests  []string
}

// AppliesTo reports whether the group should be offered on the given GOOS.
func (g Group) AppliesTo(goos string) bool {
	if g.Platforms == PlatformAll {
		return true
	}
	return goos != "windows"
}

// Manifest is the parsed file, with groups in the order they appear. Order is
// preserved deliberately: the TUI renders them in file order, and a map would
// shuffle the list between runs.
type Manifest struct {
	Groups   []Group
	Profiles []Profile
}

// MaxProfiles is how many profiles install.manifest may declare. A fourth is
// a parse error: profiles are a short menu, not a second group list.
const MaxProfiles = 3

// profilePrefix marks a section header as a profile: [profile.web].
const profilePrefix = "profile."

// Profile is a named selection of groups, declared in [profile.<id>].
type Profile struct {
	ID     string
	Label  string
	Detail string
	// Groups are group ids from the same file, in the order written.
	Groups []string
}

var (
	// ErrUnknownGroup is a profile naming a group the file does not declare.
	ErrUnknownGroup = errors.New("profile names an unknown group")
	// ErrDuplicateProfile is two [profile.<id>] sections with one id.
	ErrDuplicateProfile = errors.New("duplicate profile")
	// ErrTooManyProfiles is more than MaxProfiles profiles.
	ErrTooManyProfiles = errors.New("too many profiles")
	// ErrEmptyProfile is a profile that enables no group.
	ErrEmptyProfile = errors.New("profile enables no group")
	// ErrUnknownProfile is a lookup of a profile the file does not declare.
	ErrUnknownProfile = errors.New("unknown profile")
)

// UnknownProfileError carries the id asked for and the ids that exist.
type UnknownProfileError struct {
	ID    string
	Valid []string
}

func (e *UnknownProfileError) Error() string {
	return fmt.Sprintf("manifest: unknown profile %q (valid: %s)", e.ID, strings.Join(e.Valid, ", "))
}

func (e *UnknownProfileError) Unwrap() error { return ErrUnknownProfile }

// Profile returns the profile with the given id.
func (m *Manifest) Profile(id string) (Profile, error) {
	valid := make([]string, 0, len(m.Profiles))
	for _, p := range m.Profiles {
		if p.ID == id {
			return p, nil
		}
		valid = append(valid, p.ID)
	}
	return Profile{}, &UnknownProfileError{ID: id, Valid: valid}
}

// validateProfiles checks the profiles against the groups once the whole file
// is read, so a profile may precede the groups it names.
func (m *Manifest) validateProfiles() error {
	if len(m.Profiles) > MaxProfiles {
		return fmt.Errorf("manifest: %w: %d declared, at most %d", ErrTooManyProfiles, len(m.Profiles), MaxProfiles)
	}
	known := map[string]bool{}
	for _, g := range m.Groups {
		known[g.ID] = true
	}
	for _, p := range m.Profiles {
		if len(p.Groups) == 0 {
			return fmt.Errorf("manifest: profile %q: %w", p.ID, ErrEmptyProfile)
		}
		for _, g := range p.Groups {
			if !known[g] {
				return fmt.Errorf("manifest: profile %q: %w %q", p.ID, ErrUnknownGroup, g)
			}
		}
	}
	return nil
}

// Load reads and parses the manifest at path.
func Load(path string) (*Manifest, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("manifest: %w", err)
	}
	defer f.Close()
	return Parse(f)
}

// Parse reads a manifest from r.
func Parse(r io.Reader) (*Manifest, error) {
	m := &Manifest{}
	var cur *Group
	var curP *Profile
	// Tracks whether the open group named its platform. Defaulting silently
	// would install a Unix-only group on Windows, which is exactly the bug the
	// platform key exists to prevent.
	seenPlatforms := false

	flush := func() error {
		if curP != nil {
			return m.addProfile(*curP)
		}
		if cur == nil {
			return nil
		}
		if !seenPlatforms {
			return fmt.Errorf("manifest: group %q does not declare platforms", cur.ID)
		}
		m.Groups = append(m.Groups, *cur)
		return nil
	}

	sc := bufio.NewScanner(r)
	for line := 1; sc.Scan(); line++ {
		text := sc.Text()
		// Strip comments first: a trailing comment on an entry line would
		// otherwise be read as part of the destination.
		if i := strings.IndexByte(text, '#'); i >= 0 {
			text = text[:i]
		}
		text = strings.TrimSpace(text)
		if text == "" {
			continue
		}

		if strings.HasPrefix(text, "[") && strings.HasSuffix(text, "]") {
			if err := flush(); err != nil {
				return nil, err
			}
			cur, curP = newSection(strings.Trim(text, "[]"))
			seenPlatforms = false
			continue
		}

		if curP != nil {
			if err := parseProfileLine(curP, line, text); err != nil {
				return nil, err
			}
			continue
		}

		if cur == nil {
			return nil, fmt.Errorf("manifest: line %d: entry outside any group: %q", line, text)
		}

		if key, value, ok := strings.Cut(text, "="); ok {
			declared, err := cur.setKey(line, strings.TrimSpace(key), strings.TrimSpace(value))
			if err != nil {
				return nil, err
			}
			seenPlatforms = seenPlatforms || declared
			continue
		}

		fields := strings.Fields(text)
		if len(fields) != 2 {
			return nil, fmt.Errorf("manifest: line %d: expected \"<source> <dest>\", got %q", line, text)
		}
		cur.Entries = append(cur.Entries, Entry{Source: fields[0], Dest: fields[1]})
	}
	if err := sc.Err(); err != nil {
		return nil, fmt.Errorf("manifest: %w", err)
	}
	if err := flush(); err != nil {
		return nil, err
	}
	if err := m.validateProfiles(); err != nil {
		return nil, err
	}
	return m, nil
}

// newSection opens the section a header names: a profile for [profile.<id>],
// a group otherwise. Exactly one of the results is non-nil.
func newSection(id string) (*Group, *Profile) {
	if pid, ok := strings.CutPrefix(id, profilePrefix); ok {
		return nil, &Profile{ID: pid}
	}
	return &Group{ID: id}, nil
}

// setKey applies one "key = value" line to the group and reports whether it
// was the platforms key.
func (g *Group) setKey(line int, key, value string) (platformsDeclared bool, err error) {
	switch key {
	case "label":
		g.Label = value
	case "detail":
		g.Detail = value
	case "platforms":
		switch value {
		case "unix":
			g.Platforms = PlatformUnix
		case "all":
			g.Platforms = PlatformAll
		default:
			return false, fmt.Errorf("manifest: line %d: %w %q", line, errUnknownPlatform, value)
		}
		return true, nil
	case "fanout-source":
		g.FanoutSource = value
	case "fanout-dests":
		g.FanoutDests = strings.Fields(value)
	default:
		return false, fmt.Errorf("manifest: line %d: unknown key %q", line, key)
	}
	return false, nil
}

// addProfile appends p, refusing a second profile with the same id.
func (m *Manifest) addProfile(p Profile) error {
	for _, have := range m.Profiles {
		if have.ID == p.ID {
			return fmt.Errorf("manifest: %w %q", ErrDuplicateProfile, p.ID)
		}
	}
	m.Profiles = append(m.Profiles, p)
	return nil
}

// parseProfileLine reads one line of a [profile.<id>] section: label, detail
// and groups only.
func parseProfileLine(p *Profile, line int, text string) error {
	key, value, ok := strings.Cut(text, "=")
	if !ok {
		return fmt.Errorf("manifest: line %d: profile %q takes keys only, got %q", line, p.ID, text)
	}
	value = strings.TrimSpace(value)
	switch strings.TrimSpace(key) {
	case "label":
		p.Label = value
	case "detail":
		p.Detail = value
	case "groups":
		p.Groups = strings.Fields(value)
	default:
		return fmt.Errorf("manifest: line %d: unknown key %q in profile %q", line, strings.TrimSpace(key), p.ID)
	}
	return nil
}

// ParseLinks reads a flat links manifest: one "<source> <dest>" pair per line,
// with # comments. The private overlay uses it, so it has no groups.
func ParseLinks(r io.Reader) ([]Entry, error) {
	var out []Entry
	sc := bufio.NewScanner(r)
	for line := 1; sc.Scan(); line++ {
		text := sc.Text()
		if i := strings.IndexByte(text, '#'); i >= 0 {
			text = text[:i]
		}
		fields := strings.Fields(text)
		if len(fields) == 0 {
			continue
		}
		if len(fields) != 2 {
			return nil, fmt.Errorf("links: line %d: expected \"<source> <dest>\", got %q", line, strings.TrimSpace(text))
		}
		out = append(out, Entry{Source: fields[0], Dest: fields[1]})
	}
	if err := sc.Err(); err != nil {
		return nil, fmt.Errorf("links: %w", err)
	}
	return out, nil
}

// errUnknownPlatform is a platforms value that names no platform aval knows.
var errUnknownPlatform = errors.New("unknown platform")
