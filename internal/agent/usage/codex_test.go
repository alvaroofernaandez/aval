package usage

import (
	"path/filepath"
	"testing"
	"time"
)

// The fixtures' resets_at are 2026-11-26 13:00 UTC (live) and 2026-11-20 13:00 UTC (past).
var codexNow = time.Date(2026, 11, 21, 13, 0, 0, 0, time.UTC)

func TestReadCodexWeek(t *testing.T) {
	v := func(f float64) *float64 { return &f }
	for _, tc := range []struct {
		name string
		dir  string
		want *float64
	}{
		{"last token_count of the newest file", "weekly", v(31.5)},
		{"no rate_limits.secondary is n/a", "no_secondary", nil},
		{"a window other than 10080 minutes is n/a", "other_window", nil},
		{"a week that already reset is n/a", "expired", nil},
		{"the latest event decides, never an older one", "latest_without", nil},
		{"no sessions folder is n/a", "missing", nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := ReadCodexWeek(filepath.Join("testdata", "codex", tc.dir, "sessions"), codexNow)
			switch {
			case got == nil && tc.want == nil:
			case got == nil || tc.want == nil || *got != *tc.want:
				t.Errorf("ReadCodexWeek = %v, want %v", got, tc.want)
			}
		})
	}
}
