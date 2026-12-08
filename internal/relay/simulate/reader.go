package simulate

import (
	"bufio"
	"bytes"
	"encoding/json"
	"io"
	"time"
)

// maxLine bounds one transcript line; a longer one is skipped.
const maxLine = 16 << 20

var usageMarker = []byte(`"usage"`)

type entry struct {
	Type        string `json:"type"`
	IsSidechain bool   `json:"isSidechain"`
	Timestamp   string `json:"timestamp"`
	RequestID   string `json:"requestId"`
	Message     struct {
		ID    string `json:"id"`
		Model string `json:"model"`
		Usage *struct {
			Input         int `json:"input_tokens"`
			Output        int `json:"output_tokens"`
			CacheRead     int `json:"cache_read_input_tokens"`
			CacheCreation int `json:"cache_creation_input_tokens"`
			Split         struct {
				Ephemeral5m int `json:"ephemeral_5m_input_tokens"`
				Ephemeral1h int `json:"ephemeral_1h_input_tokens"`
			} `json:"cache_creation"`
		} `json:"usage"`
	} `json:"message"`
}

// request is the entry as a request, with no lifetime yet.
func (e entry) request() Request {
	u := e.Message.Usage
	at, _ := time.Parse(time.RFC3339, e.Timestamp)
	q := Request{At: at, Input: u.Input, Read: u.CacheRead, Output: u.Output,
		Write1h: u.Split.Ephemeral1h, Write5m: max(0, u.CacheCreation-u.Split.Ephemeral1h)}
	return q
}

// nextTTL updates the lifetime of a chain with the writes of q and returns it.
func nextTTL(ttl map[bool]time.Duration, side bool, q Request) time.Duration {
	switch {
	case q.Write1h > 0:
		ttl[side] = TTL1h
	case q.Write5m > 0:
		ttl[side] = TTL5m
	}
	return ttl[side]
}

// ReadStreams turns one Claude Code transcript into its streams: the main
// thread and the sub-agents are separate context chains, in order of first
// appearance. A line it cannot read, an entry with no usage and a synthetic
// entry are skipped; the lines of one message (same message id and request
// id) count once, with the largest output seen.
func ReadStreams(r io.Reader) []Stream {
	var out []*Stream
	index := map[bool]*Stream{}
	type ref struct {
		s *Stream
		i int
	}
	seen := map[string]ref{}
	ttl := map[bool]time.Duration{}
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 0, 64<<10), maxLine)
	for sc.Scan() {
		b := sc.Bytes()
		var e entry
		if !bytes.Contains(b, usageMarker) || json.Unmarshal(b, &e) != nil ||
			e.Type != "assistant" || e.Message.Usage == nil || e.Message.Model == "<synthetic>" {
			continue
		}
		u := e.Message.Usage
		key := ""
		if e.Message.ID != "" && e.RequestID != "" {
			key = e.Message.ID + ":" + e.RequestID
			if prev, ok := seen[key]; ok {
				prev.s.Reqs[prev.i].Output = max(prev.s.Reqs[prev.i].Output, u.Output)
				continue
			}
		}
		q := e.request()
		q.TTL = nextTTL(ttl, e.IsSidechain, q)
		s := index[e.IsSidechain]
		if s == nil {
			s = &Stream{Model: e.Message.Model}
			index[e.IsSidechain] = s
			out = append(out, s)
		}
		s.Reqs = append(s.Reqs, q)
		if key != "" {
			seen[key] = ref{s, len(s.Reqs) - 1}
		}
	}
	streams := make([]Stream, len(out))
	for i, s := range out {
		streams[i] = *s
	}
	return streams
}
