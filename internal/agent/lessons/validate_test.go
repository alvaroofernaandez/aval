package lessons

import (
	"errors"
	"strings"
	"testing"
	"time"
	"unicode/utf8"
)

func TestMaxBodyCountsRunes(t *testing.T) {
	if MaxBody != 1200 {
		t.Fatalf("MaxBody = %d, want 1200", MaxBody)
	}
	src := func(n int) string {
		return "---\ntriggers:\n  - \"**/*.go\"\n---\n" + strings.Repeat("ñ", n)
	}
	l, ok := Parse("x", src(MaxBody))
	if !ok || utf8.RuneCountInString(l.Body) != MaxBody {
		t.Errorf("a %d-rune body must load whole, got %d runes", MaxBody, utf8.RuneCountInString(l.Body))
	}
	l, _ = Parse("x", src(MaxBody+1))
	if n := utf8.RuneCountInString(l.Body); n != MaxBody {
		t.Errorf("a %d-rune body must be cut to %d runes, got %d", MaxBody+1, MaxBody, n)
	}
}

func TestValidateBodyLimitInRunes(t *testing.T) {
	ok := Spec{Paths: []string{"src/**/*.go"}, Body: strings.Repeat("ñ", MaxBody)}
	if err := Validate(ok); err != nil {
		t.Errorf("1200 multibyte runes must pass: %v", err)
	}
	ok.Body += "ñ"
	if err := Validate(ok); !errors.Is(err, ErrBodyTooLong) {
		t.Errorf("1201 runes: err = %v, want ErrBodyTooLong", err)
	}
}

func TestValidateRules(t *testing.T) {
	cases := []struct {
		name string
		spec Spec
		want error
	}{
		{"ok paths", Spec{Paths: []string{"**/*.tsx"}, Body: "b"}, nil},
		{"ok commands", Spec{Commands: []string{`^docker (run|compose)`}, Body: "b"}, nil},
		{"empty body", Spec{Paths: []string{"**/*.go"}, Body: " \n"}, ErrEmptyBody},
		{"no trigger", Spec{Body: "b"}, ErrNoTrigger},
		{"blank trigger", Spec{Paths: []string{" "}, Body: "b"}, ErrNoTrigger},
		{"bare **", Spec{Paths: []string{"**"}, Body: "b"}, ErrTrivialTrigger},
		{"bare *", Spec{Paths: []string{"*"}, Body: "b"}, ErrTrivialTrigger},
		{"**/*", Spec{Paths: []string{"**/*"}, Body: "b"}, ErrTrivialTrigger},
		{"braces only", Spec{Paths: []string{"{**,*}"}, Body: "b"}, ErrTrivialTrigger},
		{"matches every command", Spec{Commands: []string{".*"}, Body: "b"}, ErrTrivialTrigger},
		{"bad regex", Spec{Commands: []string{"(unclosed"}, Body: "b"}, ErrBadRegex},
	}
	for _, c := range cases {
		err := Validate(c.spec)
		if c.want == nil {
			if err != nil {
				t.Errorf("%s: err = %v, want nil", c.name, err)
			}
			continue
		}
		if !errors.Is(err, c.want) {
			t.Errorf("%s: err = %v, want %v", c.name, err, c.want)
		}
	}
}

func TestValidateReportsEveryProblem(t *testing.T) {
	err := Validate(Spec{Paths: []string{"**"}, Commands: []string{"("}, Body: strings.Repeat("x", MaxBody+1)})
	for _, want := range []error{ErrTrivialTrigger, ErrBadRegex, ErrBodyTooLong} {
		if !errors.Is(err, want) {
			t.Errorf("err = %v, missing %v", err, want)
		}
	}
}

// Go's regexp is linear time, so a classic evil pattern is safe; the time
// budget is what a slow pattern would trip. The clock is injected: each read
// advances it by step, so the verdict does not depend on the machine's speed.
func TestRegexTimeBudget(t *testing.T) {
	clock := func(step time.Duration) func() time.Time {
		at := time.Unix(0, 0)
		return func() time.Time { at = at.Add(step); return at }
	}
	if err := checkRegex(`(a+)+$`, time.Second, clock(time.Millisecond)); err != nil {
		t.Errorf("a fast pattern must pass: %v", err)
	}
	if err := checkRegex(`(a+)+$`, time.Second, clock(time.Minute)); !errors.Is(err, ErrSlowRegex) {
		t.Errorf("a slow pattern: err = %v, want ErrSlowRegex", err)
	}
}

func TestValidName(t *testing.T) {
	for _, n := range []string{"docker-new", "a", "ui_2.x"} {
		if !ValidName(n) {
			t.Errorf("%q must be valid", n)
		}
	}
	for _, n := range []string{"", "../x", "a/b", ".hidden", "-x", "A b", "x.md/"} {
		if ValidName(n) {
			t.Errorf("%q must be invalid", n)
		}
	}
}

// Budget from #49: validating one lesson takes under 10 ms.
func BenchmarkValidate(b *testing.B) {
	s := Spec{
		Paths:    []string{"web/src/**/*.tsx", "internal/**/*.go"},
		Commands: []string{`^docker (compose )?build\b`},
		Body:     strings.Repeat("ñ", MaxBody),
	}
	for range b.N {
		if err := Validate(s); err != nil {
			b.Fatal(err)
		}
	}
}
