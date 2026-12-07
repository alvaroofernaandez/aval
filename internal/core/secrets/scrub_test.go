package secrets

import (
	"bytes"
	"errors"
	"slices"
	"testing"
)

// scrub feeds chunks through a scrubber and returns what reached the sink.
func scrub(t *testing.T, vs []Value, chunks ...string) string {
	t.Helper()
	var out bytes.Buffer
	s := NewScrubber(&out, vs)
	for _, c := range chunks {
		if n, err := s.Write([]byte(c)); err != nil || n != len(c) {
			t.Fatalf("Write = %d, %v; want %d, nil", n, err, len(c))
		}
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	return out.String()
}

func TestScrubberReplacesTheValueWithItsName(t *testing.T) {
	got := scrub(t, []Value{{"X", "tok-abcdef"}}, "a tok-abcdef b tok-abcdef\n")
	if want := "a [secret:X] b [secret:X]\n"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestScrubberCatchesAValueSplitAcrossWrites(t *testing.T) {
	v := []Value{{"X", "tok-abcdef"}}
	in := "pre tok-abcdef post"
	for cut := 1; cut < len(in); cut++ {
		if got, want := scrub(t, v, in[:cut], in[cut:]), "pre [secret:X] post"; got != want {
			t.Errorf("cut %d: got %q, want %q", cut, got, want)
		}
	}
	var chunks []string
	for _, b := range []byte("a tok-abcdef z") {
		chunks = append(chunks, string(b))
	}
	if got, want := scrub(t, v, chunks...), "a [secret:X] z"; got != want {
		t.Errorf("bytewise: got %q, want %q", got, want)
	}
}

func TestScrubberFlushesAPartialMatchOnClose(t *testing.T) {
	if got, want := scrub(t, []Value{{"X", "tok-abcdef"}}, "ends with tok-ab"), "ends with tok-ab"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestScrubberPrefersTheLongestOverlappingValue(t *testing.T) {
	vs := []Value{{"SHORT", "abcd"}, {"LONG", "abcdefgh"}}
	if got, want := scrub(t, vs, "abcdefgh abcd"), "[secret:LONG] [secret:SHORT]"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
	if got, want := scrub(t, vs, "abcdef", "gh abcd"), "[secret:LONG] [secret:SHORT]"; got != want {
		t.Errorf("split: got %q, want %q", got, want)
	}
}

func TestScrubberSkipsValuesTooShortToRedactSafely(t *testing.T) {
	vs := []Value{{"A", "abc"}, {"E", ""}, {"B", "abcd"}}
	if got, want := scrub(t, vs, "abc abcd"), "abc [secret:B]"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestScrubberWithoutValuesIsAPassthrough(t *testing.T) {
	if got, want := scrub(t, nil, "plain ", "text"), "plain text"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestInjectedListsEveryValueTheChildReceivesOnce(t *testing.T) {
	s := NewMemory()
	for n, v := range map[string]string{"A": "aaaa-1", "B": "bbbb-2", "C": "cccc-3"} {
		_ = s.Set(n, v)
	}
	got, err := Injected(s, []string{"A", "TOKEN=B"}, []string{"cmd", "--k={{secret:C}}", "{{secret:A}}"})
	if err != nil {
		t.Fatal(err)
	}
	want := []Value{{"A", "aaaa-1"}, {"B", "bbbb-2"}, {"C", "cccc-3"}}
	if !slices.Equal(got, want) {
		t.Errorf("got %d values, want %d, or the names or values differ (not printed)", len(got), len(want))
	}
	if _, err := Injected(s, []string{"NOPE"}, nil); !errors.Is(err, ErrNotFound) {
		t.Errorf("unknown name: err = %v, want ErrNotFound", err)
	}
}
