// Package run is `aval run --task`: it turns an item of an odd/tasks file into
// a worktree and an agent, and tracks the run until it is done or blocked.
package run

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
)

var (
	ErrNoItem     = errors.New("run: no such task item")
	ErrNoOpenItem = errors.New("run: the file has no unchecked task item")
)

// Item is one task of an odd/tasks file.
type Item struct {
	ID   string // T4
	Done bool
	Text string // the statement, continuation lines joined by a space
}

// itemRe is `- [ ] T4 text`, also with a bold id: `- [x] **T4 name**: text`.
var itemRe = regexp.MustCompile(`^- \[([ xX])\] (?:\*\*)?(T\d+)\b\s*(.*)$`)

// Items returns the task items of a plan file, in order. An item continues on
// the indented lines that follow it.
func Items(src string) []Item {
	var items []Item
	open := false
	for _, line := range strings.Split(src, "\n") {
		if m := itemRe.FindStringSubmatch(line); m != nil {
			items = append(items, Item{ID: m[2], Done: m[1] != " ", Text: m[3]})
			open = true
			continue
		}
		if open && strings.TrimSpace(line) != "" && (line[0] == ' ' || line[0] == '\t') {
			items[len(items)-1].Text += " " + strings.TrimSpace(line)
			continue
		}
		open = false
	}
	for i := range items {
		items[i].Text = strings.TrimSpace(strings.ReplaceAll(items[i].Text, "**", ""))
	}
	return items
}

// Pick is the item id names, or the first unchecked one when id is empty.
func Pick(items []Item, id string) (Item, error) {
	for _, it := range items {
		if id == "" && !it.Done || id != "" && it.ID == id {
			return it, nil
		}
	}
	if id == "" {
		return Item{}, ErrNoOpenItem
	}
	return Item{}, fmt.Errorf("%w: %s", ErrNoItem, id)
}
