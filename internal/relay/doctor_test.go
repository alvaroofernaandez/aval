package relay

import "testing"

func codes(fs []Finding) []string {
	var out []string
	for _, f := range fs {
		out = append(out, f.Code)
	}
	return out
}

func sound() Facts {
	return Facts{Enabled: true, ModListed: true, ModInstalled: true, Window: 133_000, WantWindow: 133_000}
}

func TestDoctor_HealthyHasNoFindings(t *testing.T) {
	if got := Diagnose(sound()); len(got) != 0 {
		t.Fatalf("findings %v, want none", codes(got))
	}
}

func TestDoctor_FlagsModNotLoaded(t *testing.T) {
	for name, mut := range map[string]func(*Facts){
		"not listed":    func(f *Facts) { f.ModListed = false },
		"not installed": func(f *Facts) { f.ModInstalled = false },
	} {
		f := sound()
		mut(&f)
		got := codes(Diagnose(f))
		if len(got) != 1 || got[0] != FindModNotLoaded {
			t.Fatalf("%s: findings %v, want [%s]", name, got, FindModNotLoaded)
		}
	}
}

func TestDoctor_FlagsWindowMismatch(t *testing.T) {
	for _, w := range []int{0, 100_000} {
		f := sound()
		f.Window = w
		got := codes(Diagnose(f))
		if len(got) != 1 || got[0] != FindWindowMismatch {
			t.Fatalf("window %d: findings %v, want [%s]", w, got, FindWindowMismatch)
		}
	}
}

func TestDoctor_FlagsSlowSessionStartHooks(t *testing.T) {
	f := sound()
	f.SlowHooks = []string{"slow-tool"}
	got := Diagnose(f)
	if len(got) != 1 || got[0].Code != FindSlowSessionHook || got[0].Detail != "slow-tool" {
		t.Fatalf("findings %+v", got)
	}
}

func TestDoctor_RelayOffHasNoFindings(t *testing.T) {
	f := Facts{ModListed: false, Window: 0, WantWindow: 133_000, SlowHooks: []string{"x"}}
	if got := Diagnose(f); len(got) != 0 {
		t.Fatalf("findings %v, want none while the relay is off", codes(got))
	}
}
