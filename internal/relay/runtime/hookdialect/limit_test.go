package hookdialect

import (
	"bytes"
	"testing"
)

const limitLine = "model_auto_compact_token_limit = 155040 # aval-relay\n"

func TestLimit_CodexHasEarlyTrigger(t *testing.T) {
	d := All["codex"]
	if !d.EarlyTrigger || d.Window != 258_400 {
		t.Errorf("codex EarlyTrigger=%v Window=%d, want true and 258400", d.EarlyTrigger, d.Window)
	}
}

func TestSetLimit(t *testing.T) {
	d := All["codex"]
	for _, c := range []struct {
		name, in, want string
		state          LimitState
	}{
		{"empty file", "", limitLine, LimitAbsent},
		{"top of a file with tables", "model = \"x\"\n[mcp_servers.a]\ncommand = \"c\"\n", limitLine + "model = \"x\"\n[mcp_servers.a]\ncommand = \"c\"\n", LimitAbsent},
		{"ours is updated", "model_auto_compact_token_limit = 1 # aval-relay\nmodel = \"x\"\n", limitLine + "model = \"x\"\n", LimitOurs},
		{"user's is kept", "model_auto_compact_token_limit = 99000\n", "model_auto_compact_token_limit = 99000\n", LimitUser},
		{"same key in a table is not the user's", "[profiles.a]\nmodel_auto_compact_token_limit = 5\n", limitLine + "[profiles.a]\nmodel_auto_compact_token_limit = 5\n", LimitAbsent},
	} {
		t.Run(c.name, func(t *testing.T) {
			got, state := d.SetLimit([]byte(c.in), 155040)
			if string(got) != c.want || state != c.state {
				t.Errorf("SetLimit = %q, %v; want %q, %v", got, state, c.want, c.state)
			}
			again, _ := d.SetLimit(got, 155040)
			if !bytes.Equal(again, got) {
				t.Errorf("second SetLimit changed the bytes: %q", again)
			}
		})
	}
}

func TestClearLimit(t *testing.T) {
	d := All["codex"]
	for _, c := range []struct{ name, in, want string }{
		{"ours only", limitLine, ""},
		{"ours among others", limitLine + "model = \"x\"\n", "model = \"x\"\n"},
		{"user's is kept", "model_auto_compact_token_limit = 99000\n", "model_auto_compact_token_limit = 99000\n"},
		{"nothing to remove", "model = \"x\"\n", "model = \"x\"\n"},
	} {
		t.Run(c.name, func(t *testing.T) {
			if got := d.ClearLimit([]byte(c.in)); string(got) != c.want {
				t.Errorf("ClearLimit = %q, want %q", got, c.want)
			}
		})
	}
}

func TestLimitOf(t *testing.T) {
	d := All["codex"]
	for in, want := range map[string]LimitState{
		"":                                   LimitAbsent,
		limitLine:                            LimitOurs,
		"model_auto_compact_token_limit=5\n": LimitUser,
		"  model_auto_compact_token_limit = 5 # mine\n": LimitUser,
	} {
		if got := d.LimitOf([]byte(in)); got != want {
			t.Errorf("LimitOf(%q) = %v, want %v", in, got, want)
		}
	}
}
