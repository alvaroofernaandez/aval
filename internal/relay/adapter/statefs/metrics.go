package statefs

import (
	"bufio"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"time"
)

// metricsFile is the append-only log of committed relays, one JSON object a line.
const metricsFile = "metrics.jsonl"

// Metric is one committed relay, a line of metrics.jsonl.
type Metric struct {
	At      time.Time `json:"at"`
	Session string    `json:"session_id"`
	Trigger string    `json:"trigger"`
	Action  string    `json:"action"` // the answer: replace, steer, new_session
	Source  string    `json:"source"` // where the token reading came from
	Before  int       `json:"tokens_before"`
	After   int       `json:"tokens_after"`
	Floor   int       `json:"floor"`
	Repo    string    `json:"repo,omitempty"` // the repository root the relay ran in
	// Measured per relay (issue #71). Fields are only ever added. A field is
	// absent, not zero, when its source is not known.
	RelayMs       int    `json:"relay_ms,omitempty"`   // hook enter to return of the compact answer
	InstallMs     int    `json:"install_ms,omitempty"` // answer to the first measure of the new context
	Tier          string `json:"tier,omitempty"`       // T0 replace, T1 steer, T2 new session
	FreedPct      int    `json:"freed_pct,omitempty"`  // (before - after) / before
	CapsuleTokens int    `json:"capsule_tokens,omitempty"`
	TailTokens    int    `json:"tail_tokens,omitempty"`
	// CacheRead and CacheCreation are the first request after the swap, when
	// the mod reports them.
	CacheRead     int `json:"cache_read_input_tokens,omitempty"`
	CacheCreation int `json:"cache_creation_input_tokens,omitempty"`
	// Brake is why a relay was refused (no_progress, thrash, max_chain, cost_cap).
	Brake string `json:"brake,omitempty"`
	// Note is set on the line of a handoff note request (trigger "note").
	Note *NoteStats `json:"note,omitempty"`
	// Quality is set on the line of post-relay proxies (trigger "quality").
	Quality *QualityStats `json:"quality,omitempty"`
}

// QualityStats are the proxies of the first tool calls after a relay.
type QualityStats struct {
	Calls   int `json:"calls"`
	Rereads int `json:"rereads"` // Read calls of a file already read or edited
	Repeats int `json:"repeats"` // Bash commands already run
}

// NoteStats is what a handoff note cost and how it ended, so its value can be
// judged (issue #71): State is ready, failed, or skipped:<reason>.
type NoteStats struct {
	State         string  `json:"state"`
	CostUSD       float64 `json:"cost_usd,omitempty"`
	LatencyMs     int     `json:"latency_ms,omitempty"`
	CacheRead     int     `json:"cache_read_input_tokens,omitempty"`
	CacheCreation int     `json:"cache_creation_input_tokens,omitempty"`
	Words         int     `json:"words,omitempty"`
}

// AppendMetric adds m to metrics.jsonl, creating it with mode 0600. One
// write per line, so concurrent appenders never interleave inside a line.
func (s Store) AppendMetric(m Metric) error {
	line, err := json.Marshal(m)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(s.Dir, 0o700); err != nil {
		return err
	}
	f, err := os.OpenFile(filepath.Join(s.Dir, metricsFile), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	_, werr := f.Write(append(line, '\n'))
	if err := f.Close(); werr == nil {
		werr = err
	}
	return werr
}

// ReadMetrics returns every metric, oldest first; no file is no metrics. A
// line that does not parse (a torn last write) is skipped.
func (s Store) ReadMetrics() ([]Metric, error) {
	f, err := os.Open(filepath.Join(s.Dir, metricsFile))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var out []Metric
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		var m Metric
		if json.Unmarshal(sc.Bytes(), &m) == nil {
			out = append(out, m)
		}
	}
	return out, sc.Err()
}
