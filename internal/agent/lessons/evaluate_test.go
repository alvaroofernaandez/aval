package lessons

import (
	"errors"
	"testing"
)

func testLesson(t testing.TB) Lesson {
	t.Helper()
	l, ok := Parse("ui", "---\ntriggers:\n  - \"**/*.tsx\"\ncommands:\n  - '^docker build'\n---\nbody")
	if !ok {
		t.Fatal("fixture does not parse")
	}
	return l
}

func TestTestReportsFiredAndNot(t *testing.T) {
	raw := []byte(`[
	 {"tool_name":"Edit","tool_input":{"file_path":"/p/web/Card.tsx"}},
	 {"tool_name":"Bash","tool_input":{"command":"docker build ."}},
	 {"tool_name":"Edit","tool_input":{"file_path":"/p/main.go"}},
	 {"tool_name":"Bash","tool_input":{"command":"ls"}}]`)
	res, err := Test(testLesson(t), raw)
	if err != nil {
		t.Fatal(err)
	}
	want := []bool{true, true, false, false}
	if len(res) != len(want) {
		t.Fatalf("got %d results, want %d", len(res), len(want))
	}
	for i, w := range want {
		if res[i].Fired != w {
			t.Errorf("payload %d fired = %v, want %v", i, res[i].Fired, w)
		}
	}
	if res[0].Target != "/p/web/Card.tsx" || res[1].Target != "docker build ." {
		t.Errorf("targets = %q, %q", res[0].Target, res[1].Target)
	}
}

func TestTestAcceptsASingleObject(t *testing.T) {
	_, err := Test(testLesson(t), []byte(`{"tool_input":{"file_path":"/a.tsx"}}`))
	if errors.Is(err, ErrBadPayload) {
		t.Errorf("a single payload object must parse: %v", err)
	}
}

func TestTestNeedsOnePositiveAndOneNegative(t *testing.T) {
	pos := `{"tool_input":{"file_path":"/a.tsx"}}`
	neg := `{"tool_input":{"file_path":"/a.go"}}`
	if _, err := Test(testLesson(t), []byte("["+pos+"]")); !errors.Is(err, ErrNoNegative) {
		t.Errorf("positives only: err = %v, want ErrNoNegative", err)
	}
	if _, err := Test(testLesson(t), []byte("["+neg+"]")); !errors.Is(err, ErrNoPositive) {
		t.Errorf("negatives only: err = %v, want ErrNoPositive", err)
	}
	if _, err := Test(testLesson(t), []byte("["+pos+","+neg+"]")); err != nil {
		t.Errorf("both: err = %v, want nil", err)
	}
}

func TestTestRejectsBadPayloads(t *testing.T) {
	for _, raw := range []string{``, `nope`, `[]`, `[{"tool_name":"Bash"}]`} {
		if _, err := Test(testLesson(t), []byte(raw)); !errors.Is(err, ErrBadPayload) {
			t.Errorf("%q: err = %v, want ErrBadPayload", raw, err)
		}
	}
}

// The hook decides through the same Matches the test uses.
func TestTestAgreesWithMatches(t *testing.T) {
	l := testLesson(t)
	for _, p := range []string{"/a/b.tsx", "/a/b.go", "b.tsx"} {
		res, _ := Test(l, []byte(`{"tool_input":{"file_path":"`+p+`"}}`))
		if len(res) != 1 || res[0].Fired != l.Matches(p, "") {
			t.Errorf("%s: Test and Matches disagree", p)
		}
	}
}

func BenchmarkTest1000Payloads(b *testing.B) {
	l := testLesson(b)
	raw := []byte("[")
	for i := range 1000 {
		if i > 0 {
			raw = append(raw, ',')
		}
		raw = append(raw, `{"tool_name":"Edit","tool_input":{"file_path":"/p/web/src/Card.tsx"}}`...)
	}
	raw = append(raw, ']')
	b.ResetTimer()
	for range b.N {
		if _, err := Test(l, raw); !errors.Is(err, ErrNoNegative) {
			b.Fatal(err)
		}
	}
}
