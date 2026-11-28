package mcp

import "sort"

// MinRecommendTokens is the always-on cost below which a server is not worth a
// recommendation: switching it off saves too little.
const MinRecommendTokens = 500

// Row is one server with its cost and its recent use.
type Row struct {
	Server
	Cost  Cost `json:"cost"`
	Calls int  `json:"calls_30d"`
}

// Recommend picks the enabled servers with a known high cost and no calls in
// the window, biggest saving first.
func Recommend(rows []Row) []Row {
	var out []Row
	for _, r := range rows {
		if r.Enabled && r.Calls == 0 && r.Cost.Status == StatusOK && r.Cost.Tokens >= MinRecommendTokens {
			out = append(out, r)
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Cost.Tokens > out[j].Cost.Tokens })
	return out
}
