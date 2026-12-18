//go:build unix

package main

import (
	"testing"
	"time"
)

func TestUpdateRefreshChecksOnlyOnADueTickAndStopsWithCore(t *testing.T) {
	ticks := make(chan time.Time)
	done := make(chan struct{})
	dueAt := time.Date(2026, 12, 18, 9, 0, 0, 0, time.UTC)
	var checked []time.Time
	returned := make(chan struct{})
	go func() {
		refreshUpdates(dueAt.Add(-48*time.Hour), ticks, done, func(now time.Time) bool { return now.Equal(dueAt) }, func() { checked = append(checked, dueAt) })
		close(returned)
	}()
	for _, at := range []time.Time{dueAt, dueAt.Add(time.Hour)} { // the second is not due: the daily stamp is fresh
		select {
		case ticks <- at:
		case <-returned:
			t.Fatal("refreshUpdates returned before core closed")
		}
	}
	close(done)
	<-returned
	if len(checked) != 1 {
		t.Errorf("checks = %d, want 1: one due tick out of two", len(checked))
	}
}

// A stamp that cannot be written leaves due always true: core still checks at
// start and then at most once a day, never at every tick.
func TestUpdateRefreshChecksAtStartAndAtMostDailyWhateverTheStamp(t *testing.T) {
	ticks := make(chan time.Time)
	done := make(chan struct{})
	t0 := time.Date(2026, 12, 18, 9, 0, 0, 0, time.UTC)
	var checked []time.Time
	returned := make(chan struct{})
	var at time.Time
	go func() {
		refreshUpdates(t0, ticks, done, func(now time.Time) bool { at = now; return true }, func() { checked = append(checked, at) })
		close(returned)
	}()
	for _, d := range []time.Duration{10 * time.Minute, 23 * time.Hour, 25 * time.Hour} {
		select {
		case ticks <- t0.Add(d):
		case <-returned:
			t.Fatal("refreshUpdates returned before core closed")
		}
	}
	close(done)
	<-returned
	want := []time.Time{t0, t0.Add(25 * time.Hour)}
	if len(checked) != len(want) || !checked[0].Equal(want[0]) || !checked[1].Equal(want[1]) {
		t.Errorf("checks at %v, want %v: one at start, then one a day", checked, want)
	}
}
