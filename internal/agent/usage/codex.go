package usage

import (
	"bufio"
	"bytes"
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// codexWeekMinutes is the window of Codex's weekly limit in its session files.
const codexWeekMinutes = 10080

// CodexSessionsDir is where Codex keeps its session files: $CODEX_HOME/sessions,
// default ~/.codex/sessions.
func CodexSessionsDir(getenv func(string) string, home string) string {
	if d := getenv("CODEX_HOME"); d != "" {
		return filepath.Join(d, "sessions")
	}
	return filepath.Join(home, ".codex", "sessions")
}

// ReadCodexWeek is the share of the Codex weekly limit used, from
// rate_limits.secondary of the last token_count event under dir (files in path
// order; Codex names its folders by date). nil is n/a: no such event or no
// secondary limit, a window other than 10080 minutes, or a week that already
// reset. An older event never stands in for the last one, and nothing is
// estimated. Files are only read.
func ReadCodexWeek(dir string, now time.Time) *float64 {
	var files []string
	_ = filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() && strings.HasSuffix(p, ".jsonl") {
			files = append(files, p)
		}
		return nil
	})
	sort.Strings(files)
	var last *float64
	for _, p := range files {
		f, err := os.Open(p)
		if err != nil {
			continue
		}
		sc := bufio.NewScanner(f)
		sc.Buffer(make([]byte, 0, 64*1024), 16*1024*1024)
		for sc.Scan() {
			if share, ok := codexTokenCount(sc.Bytes(), now); ok {
				last = share
			}
		}
		f.Close()
	}
	return last
}

// codexTokenCount reports whether line is a token_count event and, if so, its
// weekly share (nil when the event carries no usable one).
func codexTokenCount(line []byte, now time.Time) (*float64, bool) {
	if !bytes.Contains(line, []byte(`"token_count"`)) {
		return nil, false
	}
	var ev struct {
		Payload struct {
			Type       string `json:"type"`
			RateLimits *struct {
				Secondary *struct {
					Used     *float64 `json:"used_percent"`
					Minutes  int      `json:"window_minutes"`
					ResetsAt int64    `json:"resets_at"`
				} `json:"secondary"`
			} `json:"rate_limits"`
		} `json:"payload"`
	}
	if json.Unmarshal(line, &ev) != nil || ev.Payload.Type != "token_count" {
		return nil, false
	}
	rl := ev.Payload.RateLimits
	if rl == nil || rl.Secondary == nil || rl.Secondary.Minutes != codexWeekMinutes ||
		rl.Secondary.ResetsAt <= now.Unix() {
		return nil, true
	}
	return rl.Secondary.Used, true
}
