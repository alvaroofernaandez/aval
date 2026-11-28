package mcp

import "testing"

func TestRecommendSortsByTokensSavedAndSkipsUsedOffAndCheap(t *testing.T) {
	rows := []Row{
		{Server: Server{Name: "small", Enabled: true}, Cost: Cost{Status: StatusOK, Tokens: 900}},
		{Server: Server{Name: "big", Enabled: true}, Cost: Cost{Status: StatusOK, Tokens: 9000}},
		{Server: Server{Name: "used", Enabled: true}, Cost: Cost{Status: StatusOK, Tokens: 20000}, Calls: 3},
		{Server: Server{Name: "already-off", Enabled: false}, Cost: Cost{Status: StatusOK, Tokens: 20000}},
		{Server: Server{Name: "cheap", Enabled: true}, Cost: Cost{Status: StatusOK, Tokens: MinRecommendTokens - 1}},
		{Server: Server{Name: "unknown", Enabled: true}, Cost: Cost{Status: StatusNoData}},
	}
	got := Recommend(rows)
	if len(got) != 2 || got[0].Name != "big" || got[1].Name != "small" {
		t.Fatalf("got %+v", got)
	}
}
