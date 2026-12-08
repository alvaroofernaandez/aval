package manifest

import (
	"errors"
	"strings"
	"testing"
)

const groupsSample = `
[claude]
label = Claude Code
detail = Agent config
platforms = all
config/claude/CLAUDE.md   .claude/CLAUDE.md

[skills]
label = Agent skills
detail = Skills
platforms = all
fanout-source = skills
fanout-dests = .claude/skills
`

func profileSection(id, groups string) string {
	return "\n[profile." + id + "]\nlabel = " + id + "\ndetail = d\ngroups = " + groups + "\n"
}

func TestParseProfiles(t *testing.T) {
	src := groupsSample + profileSection("minimal", "claude") + profileSection("go", "claude skills")
	m, err := Parse(strings.NewReader(src))
	if err != nil {
		t.Fatal(err)
	}
	if len(m.Profiles) != 2 || m.Profiles[0].ID != "minimal" || m.Profiles[1].ID != "go" {
		t.Fatalf("profiles = %+v, want minimal then go in file order", m.Profiles)
	}
	p, err := m.Profile("go")
	if err != nil {
		t.Fatal(err)
	}
	if p.Label != "go" || p.Detail != "d" || strings.Join(p.Groups, ",") != "claude,skills" {
		t.Errorf("profile go = %+v", p)
	}
}

func TestParseProfilesRejectsRuleBreaks(t *testing.T) {
	cases := map[string]struct {
		src  string
		want error
	}{
		"duplicate": {groupsSample + profileSection("web", "claude") + profileSection("web", "skills"), ErrDuplicateProfile},
		"fourth": {groupsSample + profileSection("minimal", "claude") + profileSection("web", "claude") +
			profileSection("go", "claude") + profileSection("extra", "claude"), ErrTooManyProfiles},
		"no groups":    {groupsSample + "\n[profile.web]\nlabel = w\ndetail = d\n", ErrEmptyProfile},
		"entry inside": {groupsSample + "\n[profile.web]\ngroups = claude\na b\n", nil},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			_, err := Parse(strings.NewReader(c.src))
			if err == nil || (c.want != nil && !errors.Is(err, c.want)) {
				t.Fatalf("err = %v, want %v", err, c.want)
			}
		})
	}
}

func TestProfileLookupListsTheValidOnes(t *testing.T) {
	m, err := Parse(strings.NewReader(groupsSample + profileSection("minimal", "claude")))
	if err != nil {
		t.Fatal(err)
	}
	_, err = m.Profile("nope")
	var u *UnknownProfileError
	if !errors.Is(err, ErrUnknownProfile) || !errors.As(err, &u) {
		t.Fatalf("err = %v, want ErrUnknownProfile as *UnknownProfileError", err)
	}
	if u.ID != "nope" || strings.Join(u.Valid, ",") != "minimal" {
		t.Errorf("error data = %+v", u)
	}
}

func TestParseProfilesRejectsAnUnknownGroup(t *testing.T) {
	src := groupsSample + profileSection("minimal", "claude") +
		profileSection("web", "claude skills") + profileSection("go", "claude nope")
	_, err := Parse(strings.NewReader(src))
	if !errors.Is(err, ErrUnknownGroup) {
		t.Fatalf("err = %v, want ErrUnknownGroup", err)
	}
}
