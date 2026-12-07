package model

import (
	"encoding/json"
	"errors"
	"fmt"
	"math/rand/v2"
	"reflect"
	"slices"
	"testing"
)

func leafOf(p ID) *Node { return &Node{Pane: p} }

// two is p1 | p2, side by side, half each; row gives p1 ratio thousandths.
func two() *Node          { return row(500) }
func row(ratio int) *Node { return &Node{Dir: Row, Ratio: ratio, A: leafOf("p1"), B: leafOf("p2")} }

func TestSplitThenCloseLeavesNoOrphanPane(t *testing.T) {
	root, err := Split(leafOf("p1"), "p1", "p2", Row)
	if err != nil {
		t.Fatal(err)
	}
	if got := Panes(root); !slices.Equal(got, []ID{"p1", "p2"}) {
		t.Fatalf("after split: panes %v, want [p1 p2]", got)
	}
	if root, err = Close(root, "p1"); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(root, leafOf("p2")) {
		t.Fatalf("after close: tree %+v, want the leaf p2 alone", root)
	}
}

func TestLayoutOperations(t *testing.T) {
	cases := []struct {
		name string
		op   func(*Node) (*Node, error)
		in   *Node
		want *Node
	}{
		{"split the second pane in columns", func(n *Node) (*Node, error) { return Split(n, "p2", "p3", Column) }, two(),
			&Node{Dir: Row, Ratio: 500, A: leafOf("p1"), B: &Node{Dir: Column, Ratio: 500, A: leafOf("p2"), B: leafOf("p3")}}},
		{"close the last pane empties the tree", func(n *Node) (*Node, error) { return Close(n, "p1") }, leafOf("p1"), nil},
		{"move a pane below another", func(n *Node) (*Node, error) { return Move(n, "p1", "p2", Column) }, two(),
			&Node{Dir: Column, Ratio: 500, A: leafOf("p2"), B: leafOf("p1")}},
		{"grow the first pane", func(n *Node) (*Node, error) { return Resize(n, "p1", Row, 100) }, two(), row(600)},
		{"grow the second pane", func(n *Node) (*Node, error) { return Resize(n, "p2", Row, 100) }, two(), row(400)},
		{"resize stops at the minimum", func(n *Node) (*Node, error) { return Resize(n, "p1", Row, -900) }, two(), row(RatioMin)},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := c.op(c.in)
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(got, c.want) {
				t.Errorf("got %s, want %s", dump(got), dump(c.want))
			}
		})
	}
}

func TestLayoutOperationErrors(t *testing.T) {
	cases := []struct {
		name string
		err  error
		want error
	}{
		{"split an unknown pane", second(Split(two(), "p9", "p3", Row)), ErrNoPane},
		{"split into an existing pane", second(Split(two(), "p1", "p2", Row)), ErrPaneExists},
		{"split in an unknown direction", second(Split(two(), "p1", "p3", "diagonal")), ErrBadLayout},
		{"close an unknown pane", second(Close(two(), "p9")), ErrNoPane},
		{"move onto itself", second(Move(two(), "p1", "p1", Row)), ErrNoPane},
		{"move an unknown pane", second(Move(two(), "p9", "p1", Row)), ErrNoPane},
		{"resize across no split", second(Resize(two(), "p1", Column, 10)), ErrNoSplit},
		{"resize an unknown pane", second(Resize(two(), "p9", Row, 10)), ErrNoPane},
		{"check a split with one child", Check(&Node{Dir: Row, Ratio: 500, A: leafOf("p1")}), ErrBadLayout},
		{"check a ratio out of bounds", Check(&Node{Dir: Row, Ratio: 1000, A: leafOf("p1"), B: leafOf("p2")}), ErrBadLayout},
		{"check a repeated pane", Check(&Node{Dir: Row, Ratio: 500, A: leafOf("p1"), B: leafOf("p1")}), ErrBadLayout},
		{"check an empty pane id", Check(leafOf("")), ErrBadLayout},
	}
	for _, c := range cases {
		if !errors.Is(c.err, c.want) {
			t.Errorf("%s: error %v, want %v", c.name, c.err, c.want)
		}
	}
}

func second(_ *Node, err error) error { return err }

func dump(n *Node) string { b, _ := json.Marshal(n); return string(b) }

// runRandom applies steps random operations, seeded by a and b, to a one-pane
// tree. After each it checks that the input is untouched, the result keeps
// every invariant, no pane is orphaned or lost, and the rects tile the window.
func runRandom(t *testing.T, a, b uint64, steps int) {
	t.Helper()
	r := rand.New(rand.NewPCG(a, b))
	root, next := leafOf("p0"), 0
	for range steps {
		panes, before := Panes(root), dump(root)
		pick := func() ID { return panes[r.IntN(len(panes))] }
		dir := []Dir{Row, Column}[r.IntN(2)]
		want, out, err := slices.Clone(panes), root, error(nil)
		next++
		p := ID(fmt.Sprint("p", next))
		switch op := r.IntN(4); {
		case len(panes) == 0:
			out, want = leafOf(p), []ID{p}
		case op == 0:
			out, err = Split(root, pick(), p, dir)
			want = append(want, p)
		case op == 1:
			p = pick()
			out, err = Close(root, p)
			want = slices.DeleteFunc(want, func(x ID) bool { return x == p })
		case op == 2:
			p, q := pick(), pick()
			if out, err = Move(root, p, q, dir); p == q && errors.Is(err, ErrNoPane) {
				out, err = root, nil
			}
		default:
			if out, err = Resize(root, pick(), dir, r.IntN(400)-200); errors.Is(err, ErrNoSplit) {
				out, err = root, nil
			}
		}
		if err != nil || dump(root) != before {
			t.Fatalf("operation on %s: %v, input now %s", before, err, dump(root))
		}
		if err := Check(out); err != nil {
			t.Fatalf("%v in %s", err, dump(out))
		}
		got := Panes(out)
		slices.Sort(got)
		if slices.Sort(want); !slices.Equal(got, want) {
			t.Fatalf("panes %v, want %v (orphan or lost pane) in %s", got, want, dump(out))
		}
		assertTiles(t, out, Rect{W: 200, H: 60})
		root = out
	}
}

// assertTiles checks that the pane rects cover every cell of area exactly once.
func assertTiles(t *testing.T, root *Node, area Rect) {
	t.Helper()
	cells := make([]int, area.W*area.H)
	for p, r := range Rects(root, area) {
		if r.W < 0 || r.H < 0 || r.X < 0 || r.Y < 0 || r.X+r.W > area.W || r.Y+r.H > area.H {
			t.Fatalf("pane %s rect %+v leaves the area %+v", p, r, area)
		}
		for y := r.Y; y < r.Y+r.H; y++ {
			for x := r.X; x < r.X+r.W; x++ {
				cells[y*area.W+x]++
			}
		}
	}
	for i, c := range cells {
		if c != 1 && root != nil {
			t.Fatalf("cell %d covered %d times in %s", i, c, dump(root))
		}
	}
}

func TestLayoutRandomSequencesKeepInvariants(t *testing.T) {
	for seed := range uint64(200) {
		runRandom(t, seed, 12, 60)
	}
}

func FuzzLayoutOperations(f *testing.F) {
	f.Add(uint64(1), uint64(2))
	f.Add(uint64(42), uint64(7))
	f.Fuzz(func(t *testing.T, a, b uint64) { runRandom(t, a, b, 40) })
}
