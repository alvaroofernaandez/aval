package claudehook

import (
	"bufio"
	"encoding/json"
	"io"
	"os"

	"github.com/alvaroofernaandez/aval/internal/relay"
)

// Observation is what a transcript says about one compaction: the exact
// context the last turn ran with and what the estimator would have guessed.
type Observation struct {
	Model string
	Floor int // tokens of the first main-thread turn since the last summary
	Chars int // bytes of the main-thread lines between the first and last turn
	Exact int // tokens of the last main-thread turn
}

// calibrate learns from the compaction a PreCompact input announces: the
// transcript still holds the whole context, so the estimate can be compared
// with the last turn's exact reading. Anything it cannot use changes nothing.
func (o Options) calibrate(raw []byte) {
	var h input
	if o.Calibration == nil || json.Unmarshal(raw, &h) != nil || h.TranscriptPath == "" ||
		(o.Paused != nil && o.Paused(h.CWD)) {
		return
	}
	f, err := os.Open(h.TranscriptPath)
	if err != nil {
		return
	}
	defer f.Close()
	obs, ok := Observe(f)
	if !ok || obs.Model == "" {
		return
	}
	est := (&relay.Estimator{}).Transcript(obs.Model, obs.Floor, obs.Chars, 0).Tokens
	ratios, _ := o.Calibration.ReadCalibration()
	e := relay.NewEstimator(ratios)
	e.Calibrate(obs.Model, est, obs.Exact)
	_ = o.Calibration.WriteCalibration(e.Ratios())
}

// usageLine is the part of a transcript line an observation reads.
type usageLine struct {
	Type        string `json:"type"`
	IsSidechain bool   `json:"isSidechain"`
	Summary     bool   `json:"isCompactSummary"`
	Message     struct {
		Model string `json:"model"`
		Usage *struct {
			Input         int `json:"input_tokens"`
			CacheCreation int `json:"cache_creation_input_tokens"`
			CacheRead     int `json:"cache_read_input_tokens"`
		} `json:"usage"`
	} `json:"message"`
}

// Observe reads a transcript in one pass, from its last compaction summary
// on; ok is false when that stretch holds fewer than two main-thread turns.
func Observe(r io.Reader) (Observation, bool) {
	var o, cur Observation
	var seen int
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 0, 64<<10), maxLine)
	for sc.Scan() {
		var l usageLine
		if json.Unmarshal(sc.Bytes(), &l) != nil || l.IsSidechain {
			continue
		}
		if l.Summary {
			o, cur, seen = Observation{}, Observation{}, 0
			continue
		}
		if u := l.Message.Usage; l.Type == "assistant" && u != nil {
			tokens := u.Input + u.CacheCreation + u.CacheRead
			if seen == 0 {
				cur.Floor = tokens
			} else {
				o = Observation{Model: l.Message.Model, Floor: cur.Floor, Chars: cur.Chars, Exact: tokens}
				cur.Chars += len(sc.Bytes())
			}
			seen++
			continue
		}
		if seen > 0 {
			cur.Chars += len(sc.Bytes())
		}
	}
	return o, seen >= 2
}
