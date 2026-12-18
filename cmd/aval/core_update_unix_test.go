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
		refreshUpdates(ticks, done, func(now time.Time) bool { return now.Equal(dueAt) }, func() { checked = append(checked, dueAt) })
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
