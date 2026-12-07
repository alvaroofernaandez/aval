//go:build unix

package api_test

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"testing"

	"github.com/alvaroofernaandez/aval/internal/core/api"
	"github.com/alvaroofernaandez/aval/internal/core/client"
)

const helperEnv = "AVAL_CONFORMANCE_TEST_CLIENT"

// goClient is the suite's client under test: this test binary, which runs
// TestConformanceClientHelper as the Go client of internal/core/client (mode
// "go") or as a double that skips the handshake version check ("blind").
func goClient(t *testing.T, mode string) api.ConformanceOptions {
	t.Setenv(helperEnv, mode) // the client process inherits it
	return api.ConformanceOptions{Protocol: api.Version, Client: []string{os.Args[0], "-test.run=^TestConformanceClientHelper$"}}
}

func find(rs []api.CaseResult, name string) (api.CaseResult, bool) {
	for _, r := range rs {
		if r.Name == name {
			return r, true
		}
	}
	return api.CaseResult{}, false
}

func TestConformanceGoClientPasses(t *testing.T) {
	rs, err := api.RunConformance(goClient(t, "go"))
	if err != nil {
		t.Fatal(err)
	}
	if len(rs) == 0 {
		t.Fatal("the suite ran no case")
	}
	for _, r := range rs {
		if r.Err != nil {
			t.Errorf("case %s: %v", r.Name, r.Err)
		}
	}
}

func TestConformanceCatchesAClientThatSkipsTheVersionCheck(t *testing.T) {
	rs, err := api.RunConformance(goClient(t, "blind"))
	if err != nil {
		t.Fatal(err)
	}
	r, ok := find(rs, "handshake-version-refused")
	if !ok {
		t.Fatal("no case handshake-version-refused")
	}
	if r.Err == nil {
		t.Error("handshake-version-refused passed for a client that ignores the version error")
	}
	if r, _ := find(rs, "handshake-hello-first"); r.Err != nil {
		t.Errorf("handshake-hello-first failed for a client that shakes hands: %v", r.Err)
	}
}

func TestConformanceFailsAClientThatNeverConnects(t *testing.T) {
	rs, err := api.RunConformance(api.ConformanceOptions{Protocol: api.Version, Client: []string{"true"}})
	if err != nil {
		t.Fatal(err)
	}
	if len(rs) == 0 {
		t.Fatal("the suite ran no case")
	}
	for _, r := range rs {
		if r.Err == nil {
			t.Errorf("case %s passed with no client", r.Name)
		}
	}
}

func TestConformanceRefusesAProtocolItHasNoSuiteFor(t *testing.T) {
	_, err := api.RunConformance(api.ConformanceOptions{Protocol: api.Version + 1, Client: []string{"true"}})
	if !errors.Is(err, api.ErrNoConformanceSuite) {
		t.Fatalf("protocol %d: %v, want ErrNoConformanceSuite", api.Version+1, err)
	}
}

// TestConformanceClientHelper is the client the tests above run, not a test:
// it follows the client contract of docs/core-protocol.md.
func TestConformanceClientHelper(t *testing.T) {
	mode := os.Getenv(helperEnv)
	if mode == "" {
		t.Skip("runs only as the conformance client")
	}
	out := func(v any) {
		b, _ := json.Marshal(v)
		fmt.Println(string(b))
	}
	raw, err := os.ReadFile(os.Getenv("AVAL_CONFORMANCE_CASE_FILE"))
	if err != nil {
		t.Fatal(err)
	}
	var c struct {
		Client []struct {
			Call   string          `json:"call"`
			Params json.RawMessage `json:"params"`
			Events int             `json:"events"`
		} `json:"client"`
	}
	if err := json.Unmarshal(raw, &c); err != nil {
		t.Fatal(err)
	}
	sock := os.Getenv("AVAL_CONFORMANCE_SOCKET")
	if mode == "blind" {
		blindDial(t, sock)
		out(map[string]any{"connect": "ok"})
		os.Exit(0) // it has no calls: the cases that need them fail, which is the point
	}
	conn, err := client.Dial(sock)
	var ae *api.Error
	switch {
	case errors.As(err, &ae):
		out(map[string]any{"connect": "error", "code": ae.Code})
		os.Exit(0)
	case err != nil:
		out(map[string]any{"connect": "error", "code": ""})
		os.Exit(0)
	}
	out(map[string]any{"connect": "ok"})
	for _, a := range c.Client {
		for i := 0; i < a.Events; i++ {
			e, err := conn.Next()
			if err != nil {
				t.Fatal(err)
			}
			out(map[string]any{"event": e})
		}
		if a.Call == "" {
			continue
		}
		var res json.RawMessage
		var params any
		if len(a.Params) > 0 {
			params = a.Params
		}
		switch err := conn.Call(a.Call, params, &res); {
		case errors.As(err, &ae):
			out(map[string]any{"error": ae})
		case err != nil:
			t.Fatal(err)
		default:
			out(map[string]any{"result": res})
		}
	}
	os.Exit(0)
}

// blindDial connects and says hello but never looks at the answer: the broken
// double of a client that skips the handshake version check.
func blindDial(t *testing.T, sock string) {
	t.Helper()
	c, err := net.Dial("unix", sock)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	if _, err := fmt.Fprintf(c, "{\"id\":1,\"method\":\"hello\",\"params\":{\"version\":%d}}\n", api.Version); err != nil {
		t.Fatal(err)
	}
	if _, err := bufio.NewReader(c).ReadBytes('\n'); err != nil {
		t.Fatal(err)
	}
}
