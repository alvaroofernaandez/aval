// Package model is the aval core domain model: workspaces, tabs, panes and
// terminals, the layout tree of each tab, and its persistence.
package model

import (
	"errors"
	"fmt"
	"slices"
)

// ID identifies a workspace, tab, pane or terminal. It never changes.
type ID string

// Dir is the direction of a split.
type Dir string

const (
	Row    Dir = "row"    // children side by side: the split divides the width
	Column Dir = "column" // children stacked: the split divides the height
)

// A split gives its first child Ratio thousandths of its area and the second
// the rest; resizing keeps each side at least RatioMin.
const (
	RatioTotal = 1000
	RatioMin   = 50
)

var (
	ErrNoPane     = errors.New("model: no such pane")
	ErrPaneExists = errors.New("model: pane already exists")
	ErrNoSplit    = errors.New("model: no split in that direction holds the pane")
	ErrBadLayout  = errors.New("model: invalid layout")
)

// Node is a node of an immutable layout tree. A leaf has a Pane and no
// children; a split has Dir, Ratio and both children A and B. The operations
// return a new tree that shares the untouched nodes and never change a node.
type Node struct {
	Pane  ID    `json:"pane,omitempty"`
	Dir   Dir   `json:"dir,omitempty"`
	Ratio int   `json:"ratio,omitempty"`
	A     *Node `json:"a,omitempty"`
	B     *Node `json:"b,omitempty"`
}

// Rect is a pane's place in cells.
type Rect struct{ X, Y, W, H int }

// Panes lists the pane ids of the tree, first to last.
func Panes(n *Node) []ID {
	if n == nil {
		return nil
	}
	if n.A == nil {
		return []ID{n.Pane}
	}
	return append(Panes(n.A), Panes(n.B)...)
}

func (d Dir) valid() bool { return d == Row || d == Column }

// Split puts pane next to target along dir: target keeps the first half, pane
// takes the second.
func Split(root *Node, target, pane ID, dir Dir) (*Node, error) {
	if !dir.valid() || pane == "" {
		return nil, ErrBadLayout
	}
	if slices.Contains(Panes(root), pane) {
		return nil, ErrPaneExists
	}
	out, ok := edit(root, target, func(l *Node) *Node {
		return &Node{Dir: dir, Ratio: RatioTotal / 2, A: l, B: &Node{Pane: pane}}
	})
	if !ok {
		return nil, ErrNoPane
	}
	return out, nil
}

// Close removes pane; its sibling takes the place of their split. Closing the
// last pane returns an empty (nil) tree.
func Close(root *Node, pane ID) (*Node, error) {
	out, ok := edit(root, pane, func(*Node) *Node { return nil })
	if !ok {
		return nil, ErrNoPane
	}
	return out, nil
}

// edit returns n with the leaf p swapped for f(leaf), copying only the path to
// it. When f returns nil the leaf goes and its sibling takes their split's place.
func edit(n *Node, p ID, f func(*Node) *Node) (*Node, bool) {
	if n == nil {
		return nil, false
	}
	if n.A == nil {
		if n.Pane != p {
			return n, false
		}
		return f(n), true
	}
	a, ok := edit(n.A, p, f)
	b := n.B
	if !ok {
		if b, ok = edit(n.B, p, f); !ok {
			return n, false
		}
		a = n.A
	}
	switch {
	case a == nil:
		return b, true
	case b == nil:
		return a, true
	}
	c := *n
	c.A, c.B = a, b
	return &c, true
}

// Move takes pane out of its place and splits target with it along dir.
func Move(root *Node, pane, target ID, dir Dir) (*Node, error) {
	rest, err := Close(root, pane)
	if err != nil {
		return nil, err
	}
	return Split(rest, target, pane, dir)
}

// Resize grows pane by delta thousandths along dir (shrinks it when delta is
// negative) by moving the border of the nearest split in dir that holds it.
// Each side keeps at least RatioMin.
func Resize(root *Node, pane ID, dir Dir, delta int) (*Node, error) {
	out, found, done := resize(root, pane, dir, delta)
	switch {
	case !found:
		return nil, ErrNoPane
	case !done:
		return nil, ErrNoSplit
	}
	return out, nil
}

func resize(n *Node, p ID, dir Dir, delta int) (out *Node, found, done bool) {
	if n == nil || n.A == nil {
		return n, n != nil && n.Pane == p, false
	}
	a, found, done := resize(n.A, p, dir, delta)
	b := n.B
	if !found {
		if b, found, done = resize(n.B, p, dir, delta); !found {
			return n, false, false
		}
		a, delta = n.A, -delta // growing the second side moves the border back
	}
	if !done && n.Dir != dir {
		return n, true, false
	}
	c := *n
	c.A, c.B = a, b
	if !done {
		c.Ratio = min(max(n.Ratio+delta, RatioMin), RatioTotal-RatioMin)
	}
	return &c, true, true
}

// Rects places every pane of the tree in area. The rects tile the area
// exactly: along each split the two sides add up to the parent.
func Rects(root *Node, area Rect) map[ID]Rect {
	out := map[ID]Rect{}
	place(root, area, out)
	return out
}

func place(n *Node, r Rect, out map[ID]Rect) {
	if n == nil {
		return
	}
	if n.A == nil {
		out[n.Pane] = r
		return
	}
	a, b := r, r
	if n.Dir == Row {
		a.W = r.W * n.Ratio / RatioTotal
		b.X, b.W = r.X+a.W, r.W-a.W
	} else {
		a.H = r.H * n.Ratio / RatioTotal
		b.Y, b.H = r.Y+a.H, r.H-a.H
	}
	place(n.A, a, out)
	place(n.B, b, out)
}

// Check returns ErrBadLayout when the tree breaks an invariant: a leaf with an
// empty id or with a direction, a split without two children, with an unknown
// direction or a ratio out of bounds, or a pane that appears twice. An empty
// (nil) tree is valid.
func Check(root *Node) error {
	return check(root, map[ID]bool{})
}

func check(n *Node, seen map[ID]bool) error {
	switch {
	case n == nil:
		return nil
	case n.A == nil && n.B == nil:
		if n.Pane == "" || n.Dir != "" || seen[n.Pane] {
			return fmt.Errorf("%w: bad or repeated pane %q", ErrBadLayout, n.Pane)
		}
		seen[n.Pane] = true
		return nil
	case n.A == nil || n.B == nil || n.Pane != "" || !n.Dir.valid() ||
		n.Ratio < RatioMin || n.Ratio > RatioTotal-RatioMin:
		return fmt.Errorf("%w: bad split %s/%d", ErrBadLayout, n.Dir, n.Ratio)
	}
	if err := check(n.A, seen); err != nil {
		return err
	}
	return check(n.B, seen)
}
