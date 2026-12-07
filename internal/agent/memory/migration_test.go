package memory

import (
	"bytes"
	"context"
	"os/exec"
	"testing"
)

// The migration the issue asks for: export from one adapter as JSONL, import
// into another, compare counts and hashes, and import again to prove it adds
// nothing. The destinations are the simulated and the real Engram.
func TestMigrationBetweenAdaptersIsLossless(t *testing.T) {
	for name, dest := range map[string]func(t *testing.T) Store{
		"engram fake": func(t *testing.T) Store { e, _ := fakeStore(t); return e },
		"engram live": func(t *testing.T) Store {
			if _, err := exec.LookPath("engram"); err != nil {
				t.Skip("engram is not installed")
			}
			return NewEngram(t.TempDir())
		},
	} {
		t.Run(name, func(t *testing.T) {
			ctx := context.Background()
			want, _ := seeded(t).Export(ctx, "")
			var buf bytes.Buffer
			if err := WriteJSONL(&buf, want); err != nil {
				t.Fatal(err)
			}
			obs, err := ReadJSONL(&buf)
			if err != nil {
				t.Fatal(err)
			}
			dst := dest(t)
			if added, err := Import(ctx, dst, obs); err != nil || added != len(want) {
				t.Fatalf("Import = %d, %v; want %d", added, err, len(want))
			}
			got, err := dst.Export(ctx, "")
			if err != nil {
				t.Fatal(err)
			}
			wc, wh := Digest(want)
			if gc, gh := Digest(got); wc != gc || wh != gh {
				t.Fatalf("destination digest %d %s, want %d %s", gc, gh, wc, wh)
			}
			if added, _ := Import(ctx, dst, obs); added != 0 {
				t.Fatalf("a second import added %d observations", added)
			}
		})
	}
}
