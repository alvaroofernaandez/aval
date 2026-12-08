package simulate

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

// line is a synthetic, content-free assistant entry.
func line(at string, side bool, id, model string, in, read, w5, w1, out int) string {
	return fmt.Sprintf(`{"type":"assistant","isSidechain":%t,"timestamp":%q,"requestId":"r-%s","message":{"id":%q,"model":%q,"usage":{"input_tokens":%d,"cache_read_input_tokens":%d,"cache_creation_input_tokens":%d,"output_tokens":%d,"cache_creation":{"ephemeral_5m_input_tokens":%d,"ephemeral_1h_input_tokens":%d}}}}`,
		side, at, id, id, model, in, read, w5+w1, out, w5, w1)
}

func TestReadStreamsSplitsSidechainsAndDedupes(t *testing.T) {
	src := strings.Join([]string{
		line("2026-01-01T09:00:00Z", false, "a", "m-1", 2, 0, 0, 1000, 10),
		line("2026-01-01T09:00:01Z", false, "a", "m-1", 2, 0, 0, 1000, 50), // same message, final output
		"not json",
		`{"type":"user","timestamp":"2026-01-01T09:00:02Z"}`,
		line("2026-01-01T09:01:00Z", true, "s", "m-2", 1, 0, 500, 0, 5),
		line("2026-01-01T09:02:00Z", false, "b", "<synthetic>", 0, 0, 0, 0, 0),
		line("2026-01-01T09:03:00Z", false, "c", "m-1", 2, 1000, 0, 200, 7),
	}, "\n")
	got := ReadStreams(strings.NewReader(src))
	if len(got) != 2 {
		t.Fatalf("streams = %d, want 2 (main and sub-agent)", len(got))
	}
	main, side := got[0], got[1]
	if main.Model != "m-1" || len(main.Reqs) != 2 || main.Reqs[0].Output != 50 {
		t.Errorf("main = %+v, want 2 requests, the first with output 50", main)
	}
	if side.Model != "m-2" || len(side.Reqs) != 1 || side.Reqs[0].Write5m != 500 {
		t.Errorf("sidechain = %+v, want one 5 minute write of 500", side)
	}
}

// The lifetime is the class of the latest write, carried forward.
func TestReadStreamsReadsTTLPerRequest(t *testing.T) {
	src := strings.Join([]string{
		line("2026-01-01T09:00:00Z", false, "a", "m", 0, 0, 0, 1000, 1),
		line("2026-01-01T09:01:00Z", false, "b", "m", 0, 1000, 0, 0, 1), // no write: keeps 1h
		line("2026-01-01T09:02:00Z", false, "c", "m", 0, 1000, 300, 0, 1),
	}, "\n")
	reqs := ReadStreams(strings.NewReader(src))[0].Reqs
	want := []time.Duration{TTL1h, TTL1h, TTL5m}
	for i, w := range want {
		if reqs[i].TTL != w {
			t.Errorf("request %d TTL = %v, want %v", i, reqs[i].TTL, w)
		}
	}
	if reqs[0].At != time.Date(2026, 1, 1, 9, 0, 0, 0, time.UTC) {
		t.Errorf("At = %v", reqs[0].At)
	}
}
