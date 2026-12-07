package transcript

import (
	"slices"
	"strings"
	"testing"
)

const rollout = `{"type":"event_msg","payload":{"type":"user_message","message":"first"}}
{"type":"event_msg","payload":{"type":"token_count","info":{"last_token_usage":{"total_tokens":1200},"model_context_window":200000}}}
{"type":"event_msg","payload":{"type":"user_message","message":"second"}}
`

func TestTranscript_Since_ReadsFromTheMarker(t *testing.T) {
	all := Since(FormatCodex, strings.NewReader(rollout), 0)
	if !slices.Equal(all.Prompts, []string{"first", "second"}) || all.Tokens != 1200 || all.Window != 200000 {
		t.Fatalf("whole read: %+v", all)
	}
	if all.Next != int64(len(rollout)) {
		t.Fatalf("Next = %d, want %d", all.Next, len(rollout))
	}
	grown := rollout + `{"type":"event_msg","payload":{"type":"user_message","message":"third"}}` + "\n"
	more := Since(FormatCodex, strings.NewReader(grown), all.Next)
	if !slices.Equal(more.Prompts, []string{"third"}) {
		t.Fatalf("from the marker: %+v, want only the new request", more)
	}
}

func TestTranscript_Since_LeavesAHalfWrittenLine(t *testing.T) {
	cut := rollout + `{"type":"event_msg","payload":{"type":"user_mess`
	got := Since(FormatCodex, strings.NewReader(cut), 0)
	if got.Next != int64(len(rollout)) || len(got.Prompts) != 2 {
		t.Fatalf("got %+v, want to stop before the partial line", got)
	}
}
