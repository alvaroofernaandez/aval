package contextport

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"testing"
)

// RunFilterContract is the behaviour every OutputFilter adapter must share.
// fresh returns the adapter and the Runner it runs commands with, so the
// contract can measure the raw output the adapter is meant to shrink.
func RunFilterContract(t *testing.T, fresh func(t *testing.T) (OutputFilter, Runner)) {
	ctx := context.Background()
	dir := func(t *testing.T) string {
		d := t.TempDir()
		for _, n := range []string{"alpha.txt", "beta.txt", "gamma.txt", "delta.txt", "epsilon.txt"} {
			if err := os.WriteFile(filepath.Join(d, n), []byte("x\n"), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		return d
	}

	t.Run("filtered output is never bigger than the raw output", func(t *testing.T) {
		f, run := fresh(t)
		d := dir(t)
		raw, err := Passthrough{Run: run}.Filter(ctx, d, "ls -la")
		if err != nil || len(raw) == 0 {
			t.Fatalf("raw run = %q, %v; want output", raw, err)
		}
		got, err := f.Filter(ctx, d, "ls -la")
		if err != nil {
			t.Fatal(err)
		}
		if len(got) == 0 || len(got) > len(raw) {
			t.Fatalf("%s filtered to %d bytes, raw is %d", f.Name(), len(got), len(raw))
		}
	})

	t.Run("a command with no equivalent runs unchanged", func(t *testing.T) {
		f, _ := fresh(t)
		got, err := f.Filter(ctx, dir(t), "printf 'one\\ntwo\\n'")
		if err != nil || !bytes.Equal(got, []byte("one\ntwo\n")) {
			t.Fatalf("Filter = %q, %v; want the raw output", got, err)
		}
	})

	t.Run("stderr is part of what the agent sees", func(t *testing.T) {
		f, _ := fresh(t)
		got, err := f.Filter(ctx, dir(t), "printf 'oops\\n' >&2")
		if err != nil || !bytes.Equal(got, []byte("oops\n")) {
			t.Fatalf("Filter = %q, %v; want stderr in the output", got, err)
		}
	})
}
