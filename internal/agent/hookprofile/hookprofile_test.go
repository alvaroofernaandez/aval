package hookprofile

import (
	"testing"
	"time"
)

func env(v string) func(string) string {
	return func(k string) string {
		if k == EnvVar {
			return v
		}
		return ""
	}
}

func TestActive_DefaultsToStrict(t *testing.T) {
	p, warn := Active(env(""))
	if p != Strict || warn != "" {
		t.Fatalf("got %v %q, want strict and no warning", p, warn)
	}
}

func TestActive_ParsesEachProfile(t *testing.T) {
	for v, want := range map[string]Profile{"minimal": Minimal, "standard": Standard, "strict": Strict, " Minimal ": Minimal} {
		if got, warn := Active(env(v)); got != want || warn != "" {
			t.Errorf("%q: got %v %q, want %v", v, got, warn, want)
		}
	}
}

func TestActive_UnknownFallsBackToStrictWithWarning(t *testing.T) {
	p, warn := Active(env("paranoid"))
	if p != Strict || warn == "" {
		t.Fatalf("got %v %q, want strict and a warning", p, warn)
	}
}

func TestEnabled_Table(t *testing.T) {
	cases := []struct {
		hook string
		on   map[Profile]bool
	}{
		{"guard", map[Profile]bool{Minimal: true, Standard: true, Strict: true}},
		{"lessons", map[Profile]bool{Minimal: true, Standard: true, Strict: true}},
		{"rtk-rewrite", map[Profile]bool{Minimal: false, Standard: true, Strict: true}},
		{"fmt", map[Profile]bool{Minimal: false, Standard: true, Strict: true}},
		{"design-gate", map[Profile]bool{Minimal: false, Standard: true, Strict: true}},
		{"done-gate", map[Profile]bool{Minimal: false, Standard: false, Strict: true}},
		{"design-shot-stop", map[Profile]bool{Minimal: false, Standard: false, Strict: true}},
		{"rate-guard", map[Profile]bool{Minimal: true, Standard: true, Strict: true}},
		{"unlisted-hook", map[Profile]bool{Minimal: true, Standard: true, Strict: true}},
	}
	for _, c := range cases {
		for p, want := range c.on {
			if got := Enabled(c.hook, p); got != want {
				t.Errorf("Enabled(%s, %v) = %v, want %v", c.hook, p, got, want)
			}
		}
	}
}

func TestGuardIsActiveUnderEveryProfile(t *testing.T) {
	for _, p := range []Profile{Minimal, Standard, Strict} {
		if !Enabled("guard", p) {
			t.Errorf("guard off under %v", p)
		}
	}
}

func TestInactive_ListsWhatIsOff(t *testing.T) {
	got := Inactive(Standard)
	if len(got) != 2 || got[0] != "design-shot-stop" || got[1] != "done-gate" {
		t.Fatalf("got %v", got)
	}
	if len(Inactive(Strict)) != 0 {
		t.Fatal("strict must have nothing off")
	}
}

func TestOffLine_NamesHookAndProfile(t *testing.T) {
	if got, want := OffLine("fmt", Minimal), "aval hook fmt: off under AVAL_HOOK_PROFILE=minimal"; got != want {
		t.Fatalf("got %q want %q", got, want)
	}
}

func BenchmarkActive(b *testing.B) {
	g := env("minimal")
	for range b.N {
		p, _ := Active(g)
		Enabled("done-gate", p)
	}
}

func TestLookupIsUnderOneMillisecond(t *testing.T) {
	g := env("standard")
	start := time.Now()
	for range 1000 {
		p, _ := Active(g)
		Enabled("fmt", p)
	}
	if per := time.Since(start) / 1000; per > time.Millisecond {
		t.Fatalf("%s per lookup", per)
	}
}
