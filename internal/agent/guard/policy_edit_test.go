package guard

import (
	"errors"
	"testing"
)

func TestSetLevelReplacesOrAppends(t *testing.T) {
	got, err := SetLevel("# mine\nlevel docker-prune ask\nprotect *.pem\n", "docker-prune", "allow")
	if err != nil || got != "# mine\nlevel docker-prune allow\nprotect *.pem\n" {
		t.Errorf("replace: %q, %v", got, err)
	}
	got, err = SetLevel("# mine", "secret-read", "ask")
	if err != nil || got != "# mine\nlevel secret-read ask\n" {
		t.Errorf("append: %q, %v", got, err)
	}
	got, err = SetLevel("", "secret-read", "deny")
	if err != nil || got != "level secret-read deny\n" {
		t.Errorf("empty: %q, %v", got, err)
	}
}

func TestSetLevelRejectsWhatTheLoaderWouldIgnore(t *testing.T) {
	for _, c := range [][2]string{{"nope", "ask"}, {"docker-prune", "maybe"}, {"", "ask"}} {
		if _, err := SetLevel("", c[0], c[1]); !errors.Is(err, ErrPolicy) {
			t.Errorf("%v: err = %v, want ErrPolicy", c, err)
		}
	}
}

func TestAddProtect(t *testing.T) {
	got, err := AddProtect("level docker-prune ask\n", "~/.kube", "/home/u")
	if err != nil || got != "level docker-prune ask\nprotect ~/.kube\n" {
		t.Errorf("got %q, %v", got, err)
	}
	again, _ := AddProtect(got, "~/.kube", "/home/u")
	if again != got {
		t.Errorf("a repeated path was added twice: %q", again)
	}
	for _, bad := range []string{"", "[", "relative/dir", "two words"} {
		if _, err := AddProtect("", bad, "/home/u"); !errors.Is(err, ErrPolicy) {
			t.Errorf("%q: err = %v, want ErrPolicy", bad, err)
		}
	}
}

func TestAddAllow(t *testing.T) {
	got, err := AddAllow("# mine\nrm -rf /opt/a\n", "  rm   -rf /opt/b ")
	if err != nil || got != "# mine\nrm -rf /opt/a\nrm -rf /opt/b\n" {
		t.Errorf("got %q, %v", got, err)
	}
	again, _ := AddAllow(got, "rm -rf /opt/b")
	if again != got {
		t.Errorf("a repeated command was added twice: %q", again)
	}
	for _, bad := range []string{"", "   ", "# comment", "a\nb"} {
		if _, err := AddAllow("", bad); !errors.Is(err, ErrPolicy) {
			t.Errorf("%q: err = %v, want ErrPolicy", bad, err)
		}
	}
}

func TestRulesListsEveryRuleOnce(t *testing.T) {
	got := Rules()
	if len(got) != len(ruleText) {
		t.Fatalf("Rules() = %v, want %d ids", got, len(ruleText))
	}
	for i := 1; i < len(got); i++ {
		if got[i-1] >= got[i] {
			t.Errorf("not sorted or repeated: %v", got)
		}
	}
}
