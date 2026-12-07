package api

import (
	"fmt"
	"testing"
)

func TestALosslessQueueTurnsDroppedOutputIntoOneResyncAndNeverAGap(t *testing.T) {
	q := newQueue()
	q.lossless = true
	for i := range QueueMax + 100 {
		if !q.push(out("t1", fmt.Sprint(i))) {
			t.Fatalf("push %d refused with outputs still in the queue", i)
		}
	}
	got := q.pop()
	if len(got) > QueueMax {
		t.Errorf("%d events waiting, want at most %d", len(got), QueueMax)
	}
	if got[0].Event != EvResync || got[0].Terminal != "t1" {
		t.Fatalf("first event %+v, want the resync marker of t1", got[0])
	}
	for _, e := range got {
		if e.Event == EvGap {
			t.Fatalf("a lossless queue produced %+v", e)
		}
	}
	if got[1].Event != EvOutput {
		t.Errorf("the marker must be followed by the outputs that survived, got %+v", got[1])
	}
}
