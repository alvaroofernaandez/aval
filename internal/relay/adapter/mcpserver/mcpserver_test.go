package mcpserver

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/alvaroofernaandez/aval/internal/relay"
)

// memHandoffs behaves like statefs: first adopter wins, newest epoch counts.
type memHandoffs struct {
	mu      sync.Mutex
	chains  map[string][]relay.Handoff
	adopted map[string]string // chain/epoch to adopter
}

func newMem() *memHandoffs {
	return &memHandoffs{chains: map[string][]relay.Handoff{}, adopted: map[string]string{}}
}

func (m *memHandoffs) PutCheckpoint(chain, text string, at time.Time) (int, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	n := len(m.chains[chain]) + 1
	m.chains[chain] = append(m.chains[chain], relay.Handoff{Epoch: n, Text: text, At: at})
	return n, nil
}

func (m *memHandoffs) CheckpointState(chain string) (int, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	n := len(m.chains[chain])
	_, taken := m.adopted[fmt.Sprint(chain, n)]
	return n, n > 0 && !taken
}

func (m *memHandoffs) AdoptCheckpoint(chain, adopter string) (relay.Handoff, string, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	n := len(m.chains[chain])
	if n == 0 {
		return relay.Handoff{}, "", false, nil
	}
	key := fmt.Sprint(chain, n)
	if by, taken := m.adopted[key]; taken {
		return relay.Handoff{}, by, true, nil
	}
	m.adopted[key] = adopter
	return m.chains[chain][n-1], "", true, nil
}

func testOpts(store Handoffs) Options {
	return Options{
		Handoffs: store, Chain: "tree-a", Adopter: "chat-a",
		Policy: relay.DefaultPolicy(),
		Now:    func() time.Time { return time.Unix(1000, 0) },
	}
}

type reply struct {
	Result json.RawMessage `json:"result"`
	Error  *struct {
		Code int `json:"code"`
	} `json:"error"`
}

// session runs requests (method, params) through one server and returns the
// replies by id (the position, from 1). Notifications get no reply.
func session(t *testing.T, opt Options, calls ...[2]any) map[int]reply {
	t.Helper()
	var in bytes.Buffer
	in.WriteString(`{"jsonrpc":"2.0","id":0,"method":"initialize","params":{"protocolVersion":"2025-06-18","clientInfo":{"name":"mystery-agent","version":"1"}}}` + "\n")
	for i, c := range calls {
		raw, _ := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": i + 1, "method": c[0], "params": c[1]})
		in.Write(append(raw, '\n'))
	}
	var out bytes.Buffer
	if err := Serve(context.Background(), &in, &out, opt); err != nil {
		t.Fatalf("Serve: %v", err)
	}
	got := map[int]reply{}
	for _, line := range strings.Split(out.String(), "\n") {
		if line == "" {
			continue
		}
		var r struct {
			ID int `json:"id"`
			reply
		}
		if err := json.Unmarshal([]byte(line), &r); err != nil {
			t.Fatalf("reply %q: %v", line, err)
		}
		got[r.ID] = r.reply
	}
	return got
}

func call(tool string, args map[string]any) [2]any {
	return [2]any{"tools/call", map[string]any{"name": tool, "arguments": args}}
}

// text is the text of a tools/call result.
func text(t *testing.T, r reply) string {
	t.Helper()
	var res struct {
		Content []struct{ Text string } `json:"content"`
		IsError bool                    `json:"isError"`
	}
	if err := json.Unmarshal(r.Result, &res); err != nil || len(res.Content) != 1 {
		t.Fatalf("not a tool result: %s (%v)", r.Result, err)
	}
	return res.Content[0].Text
}

// body is the JSON before the trailing relay line.
func body(t *testing.T, s string) map[string]any {
	t.Helper()
	i := strings.LastIndex(s, "\nrelay: ")
	if i < 0 {
		t.Fatalf("no relay line in %q", s)
	}
	var m map[string]any
	if err := json.Unmarshal([]byte(s[:i]), &m); err != nil {
		t.Fatalf("body %q: %v", s[:i], err)
	}
	return m
}

func TestMCP_ListsTheFloor(t *testing.T) {
	got := session(t, testOpts(newMem()),
		[2]any{"tools/list", map[string]any{}},
		[2]any{"resources/list", map[string]any{}},
		[2]any{"prompts/list", map[string]any{}})
	for id, want := range map[int][]string{
		1: {"relay_status", "relay_checkpoint", "relay_resume", "relay_ledger"},
		2: {"aval://relay/capsule/current", "aval://relay/ledger", "aval://relay/status"},
		3: {`"continue"`},
	} {
		raw := string(got[id].Result)
		for _, w := range want {
			if !strings.Contains(raw, w) {
				t.Errorf("reply %d lacks %s: %s", id, w, raw)
			}
		}
	}
}

func TestMCP_StatusCarriesDueLine(t *testing.T) {
	opt := testOpts(newMem())
	got := session(t, opt,
		call("relay_status", nil),
		call("relay_status", map[string]any{"context_tokens": 300000}),
		call("relay_ledger", nil),
		call("relay_resume", nil),
		call("nonexistent_tool", nil))
	for id, want := range map[int]string{1: "relay: ok", 2: "relay: due", 3: "relay: ok", 4: "relay: ok", 5: "relay: ok"} {
		s := text(t, got[id])
		if lines := strings.Split(s, "\n"); lines[len(lines)-1] != want {
			t.Errorf("result %d ends with %q, want %q", id, lines[len(lines)-1], want)
		}
	}
	st := body(t, text(t, got[2]))
	if st["due"] != true || st["tier"] != "T3" {
		t.Errorf("status = %v, want due and T3", st)
	}
}

func TestMCP_ResumeAdoptsOnce(t *testing.T) {
	store := newMem()
	a := testOpts(store)
	session(t, a, call("relay_checkpoint", map[string]any{"next_step": "ship it"}))

	b := testOpts(store)
	b.Adopter = "chat-b"
	first := body(t, text(t, session(t, b, call("relay_resume", nil))[1]))
	if !strings.Contains(fmt.Sprint(first["capsule"]), "ship it") || first["none"] != nil {
		t.Fatalf("first resume = %v, want the capsule", first)
	}
	c := testOpts(store)
	c.Adopter = "chat-c"
	second := body(t, text(t, session(t, c, call("relay_resume", nil))[1]))
	if second["none"] != true || second["adopted_by"] != "chat-b" || second["capsule"] != nil {
		t.Fatalf("second resume = %v, want none adopted by chat-b", second)
	}
}

func TestMCP_ResumeIsScopedToTheWorkingTree(t *testing.T) {
	store := newMem()
	session(t, testOpts(store), call("relay_checkpoint", map[string]any{"next_step": "x"}))
	other := testOpts(store)
	other.Chain = "tree-b"
	res := body(t, text(t, session(t, other, call("relay_resume", nil))[1]))
	if res["none"] != true || res["adopted_by"] != nil {
		t.Fatalf("resume in another tree = %v, want none", res)
	}
}

func TestMCP_CheckpointRedactsAndNotifies(t *testing.T) {
	store := newMem()
	opt := testOpts(store)
	var notified []string
	opt.Notify = func(s string) { notified = append(notified, s) }
	secret := "sk-ant-abcdefghijklmnopqrstuvwxyz0123"
	session(t, opt, call("relay_checkpoint", map[string]any{
		"next_step": "use " + secret, "decisions": []string{"keep " + secret},
		"objective": "port the parser",
	}))
	h := store.chains["tree-a"]
	if len(h) != 1 || strings.Contains(h[0].Text, secret) || !strings.Contains(h[0].Text, "[redacted]") ||
		!strings.Contains(h[0].Text, "port the parser") {
		t.Fatalf("stored = %+v, want the capsule with the secret masked", h)
	}
	if len(notified) != 1 || !strings.Contains(notified[0], "new chat") {
		t.Fatalf("notified = %q, want the new-chat notice even if the model never reads the rules", notified)
	}
}

func TestMCP_IgnoredNotification_StatusReoffers(t *testing.T) {
	store := newMem()
	got := session(t, testOpts(store),
		call("relay_checkpoint", map[string]any{"next_step": "x"}),
		call("relay_status", nil))
	st := body(t, text(t, got[2]))
	if st["handoff"] != "pending" || st["epoch"] != float64(1) {
		t.Fatalf("status = %v, want the handoff pending at epoch 1", st)
	}
}

func TestGenericProfile_UnknownClientIsT3(t *testing.T) {
	got := session(t, testOpts(newMem()), call("relay_status", nil))
	st := body(t, text(t, got[1]))
	if st["runtime"] != "mystery-agent" || st["tier"] != "T3" {
		t.Fatalf("status = %v, want the generic profile at T3", st)
	}
}

func TestMCP_IdentifyOverridesTheGenericProfile(t *testing.T) {
	opt := testOpts(newMem())
	opt.Identify = func(name string) (Runtime, bool) {
		return Runtime{Name: "known", Caps: relay.Capabilities{Compaction: relay.CompactionReplace}}, name == "mystery-agent"
	}
	st := body(t, text(t, session(t, opt, call("relay_status", nil))[1]))
	if st["runtime"] != "known" || st["tier"] != "T0" {
		t.Fatalf("status = %v, want the identified runtime", st)
	}
}

func TestMCP_LedgerListsRunningFinishedAndLost(t *testing.T) {
	opt := testOpts(newMem())
	opt.Ledger = func() relay.Ledger {
		return relay.Ledger{Jobs: []relay.Job{
			{ID: "a", State: relay.JobRunning}, {ID: "b", State: relay.JobFinished}, {ID: "c", State: relay.JobLost}}}
	}
	got := session(t, opt, call("relay_ledger", nil), call("relay_status", nil))
	raw := text(t, got[1])
	for _, w := range []string{`"running"`, `"finished"`, `"lost"`} {
		if !strings.Contains(raw, w) {
			t.Errorf("ledger lacks %s: %s", w, raw)
		}
	}
	if st := body(t, text(t, got[2])); st["jobs"] != float64(1) {
		t.Errorf("status jobs = %v, want 1 running", st["jobs"])
	}
}

// BenchmarkStatus measures the 50 ms budget of relay_status from cached state
// (a target of #67, read from the benchmark, never asserted on a clock).
func BenchmarkStatus(b *testing.B) {
	opt := testOpts(newMem())
	line := []byte(`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"relay_status","arguments":{}}}` + "\n")
	for b.Loop() {
		var out bytes.Buffer
		if err := Serve(context.Background(), bytes.NewReader(line), &out, opt); err != nil {
			b.Fatal(err)
		}
	}
}

func TestMCP_ProtocolErrors(t *testing.T) {
	got := session(t, testOpts(newMem()), [2]any{"no/such/method", map[string]any{}})
	if got[1].Error == nil || got[1].Error.Code != -32601 {
		t.Fatalf("unknown method reply = %+v, want -32601", got[1])
	}
	var out bytes.Buffer
	if err := Serve(context.Background(), strings.NewReader("{not json\n"), &out, testOpts(newMem())); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "-32700") {
		t.Fatalf("malformed input reply = %q, want a parse error", out.String())
	}
}
