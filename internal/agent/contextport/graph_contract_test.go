package contextport

import (
	"context"
	"testing"
)

// GraphFixture is what a CodeGraph contract run works on: a repository whose
// last commit changed the function Symbol, and the base that shows the change.
// Symbol is empty for an adapter that never reports one (passthrough).
type GraphFixture struct {
	Repo, Base, Symbol string
}

// RunGraphContract is the behaviour every CodeGraph adapter must share.
func RunGraphContract(t *testing.T, fresh func(t *testing.T) (CodeGraph, GraphFixture)) {
	t.Run("a change is reported as the symbol it touched", func(t *testing.T) {
		g, fx := fresh(t)
		if fx.Symbol == "" {
			t.Skip("an adapter without a graph reports no symbol")
		}
		got, err := g.Impact(context.Background(), fx.Repo, fx.Base)
		if err != nil {
			t.Fatal(err)
		}
		for _, s := range got.Changed {
			if s.Name == fx.Symbol {
				return
			}
		}
		t.Fatalf("Impact.Changed = %+v, want it to hold %q", got.Changed, fx.Symbol)
	})

	t.Run("no change is an empty impact and not an error", func(t *testing.T) {
		g, fx := fresh(t)
		got, err := g.Impact(context.Background(), fx.Repo, "HEAD")
		if err != nil || len(got.Changed) != 0 {
			t.Fatalf("Impact = %+v, %v; want nothing changed and no error", got, err)
		}
	})

	t.Run("a canceled context is an error", func(t *testing.T) {
		g, fx := fresh(t)
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		if _, err := g.Impact(ctx, fx.Repo, fx.Base); err == nil {
			t.Fatal("Impact with a canceled context returned no error")
		}
	})
}
