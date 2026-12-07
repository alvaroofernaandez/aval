package api

import (
	"bufio"
	"bytes"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"reflect"
	"strings"
	"time"
)

// The conformance suite: recorded scripts of what a core says to a client and
// what the client must then report, one JSON file per case, for clients in any
// language (docs/core-protocol.md, "Conformance"). RunConformance plays the
// core: for each case it starts the client command with the socket it listens
// on, plays the script and compares the lines the client printed.

//go:embed conformance
var conformanceFS embed.FS

// ErrNoConformanceSuite is a protocol version this build has no suite for.
var ErrNoConformanceSuite = errors.New("aval core: no conformance suite for that protocol version")

// caseTimeout bounds one case: a client that stalls fails it, it does not hang.
const caseTimeout = 15 * time.Second

// ConformanceOptions say which suite to run and the client to run it against.
type ConformanceOptions struct {
	Protocol int      // the protocol version the client targets
	Client   []string // the client command and its arguments
}

// CaseResult is one case of the suite: Err is nil when the client passed.
type CaseResult struct {
	Name string
	Err  error
}

// conformanceCase is a case file. Client is for the client under test, which
// reads it from AVAL_CONFORMANCE_CASE_FILE; the runner reads Script and Expect.
type conformanceCase struct {
	Script []struct {
		Recv  map[string]any `json:"recv"`
		Send  map[string]any `json:"send"`
		Close bool           `json:"close"`
	} `json:"script"`
	Expect []any `json:"expect"`
}

// RunConformance runs every case of the suite for o.Protocol against o.Client.
func RunConformance(o ConformanceOptions) ([]CaseResult, error) {
	dir := fmt.Sprintf("conformance/v%d", o.Protocol)
	files, err := fs.Glob(conformanceFS, dir+"/*.json")
	if err != nil || len(files) == 0 {
		return nil, fmt.Errorf("%w: %d", ErrNoConformanceSuite, o.Protocol)
	}
	if len(o.Client) == 0 {
		return nil, errors.New("aval core: no client command to run the suite against")
	}
	tmp, err := os.MkdirTemp("", "aval-conf-") // short: a socket path is capped near 104 bytes
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(tmp)
	var results []CaseResult
	for _, f := range files {
		name := strings.TrimSuffix(path.Base(f), ".json")
		raw, err := fs.ReadFile(conformanceFS, f)
		if err != nil {
			return nil, err
		}
		results = append(results, CaseResult{name, runCase(o, tmp, raw)})
	}
	return results, nil
}

// clientProc is the client command of one case.
type clientProc struct {
	cmd            *exec.Cmd
	stdout, stderr bytes.Buffer
	done           chan struct{} // closed when the process has exited
	err            error         // its exit status, set before done closes
}

func startClient(o ConformanceOptions, sock, caseFile string) (*clientProc, error) {
	p := &clientProc{done: make(chan struct{})}
	p.cmd = exec.Command(o.Client[0], o.Client[1:]...)
	p.cmd.Stdout, p.cmd.Stderr = &p.stdout, &p.stderr
	p.cmd.Env = append(os.Environ(),
		"AVAL_CONFORMANCE_SOCKET="+sock,
		"AVAL_CONFORMANCE_CASE_FILE="+caseFile,
		fmt.Sprintf("AVAL_CONFORMANCE_PROTOCOL=%d", o.Protocol))
	if err := p.cmd.Start(); err != nil {
		return nil, err
	}
	go func() {
		p.err = p.cmd.Wait()
		close(p.done)
	}()
	return p, nil
}

// stop kills the process and waits for it, so its output is complete.
func (p *clientProc) stop() {
	_ = p.cmd.Process.Kill()
	<-p.done
}

func runCase(o ConformanceOptions, tmp string, raw []byte) (err error) {
	var c conformanceCase
	if err := json.Unmarshal(raw, &c); err != nil {
		return err
	}
	caseFile := filepath.Join(tmp, "case.json")
	if err := os.WriteFile(caseFile, raw, 0o600); err != nil {
		return err
	}
	sock := filepath.Join(tmp, "c.sock")
	ln, err := net.Listen("unix", sock)
	if err != nil {
		return err
	}
	defer ln.Close()
	p, err := startClient(o, sock, caseFile)
	if err != nil {
		return err
	}
	defer func() {
		p.stop()
		if err != nil && p.stderr.Len() > 0 {
			err = fmt.Errorf("%w (client stderr: %s)", err, strings.TrimSpace(p.stderr.String()))
		}
	}()
	timeout := time.After(caseTimeout)

	accepted := make(chan net.Conn, 1)
	go func() {
		if conn, err := ln.Accept(); err == nil {
			accepted <- conn
		}
	}()
	var conn net.Conn
	select {
	case conn = <-accepted:
	case <-p.done:
		return fmt.Errorf("the client exited before it connected (%v)", p.err)
	case <-timeout:
		return errors.New("the client did not connect in time")
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(caseTimeout))
	if err := play(c, conn); err != nil {
		return err
	}
	conn.Close()
	select {
	case <-p.done:
		if p.err != nil {
			return fmt.Errorf("the client failed: %w", p.err)
		}
	case <-timeout:
		return errors.New("the client did not exit in time")
	}
	return compareOutput(c.Expect, p.stdout.Bytes())
}

// play runs the script on conn: the lines the core sends, the requests it
// expects. "@name" in a recv binds the value the client sent (its request id,
// say, which differs per name) and in a send repeats it.
func play(c conformanceCase, conn net.Conn) error {
	r := bufio.NewReaderSize(conn, MaxLine)
	caps := map[string]any{}
	for i, step := range c.Script {
		switch {
		case step.Recv != nil:
			line, err := r.ReadBytes('\n')
			if err != nil {
				return fmt.Errorf("step %d: waiting for a request: %w", i+1, err)
			}
			var got map[string]any
			if err := json.Unmarshal(line, &got); err != nil {
				return fmt.Errorf("step %d: the client sent a line that is not a JSON object: %q", i+1, line)
			}
			if id, ok := got["id"].(float64); !ok || id < 1 || id != float64(uint64(id)) {
				return fmt.Errorf("step %d: request id %v is not a positive integer", i+1, got["id"])
			}
			if err := match(step.Recv, got, caps, "request"); err != nil {
				return fmt.Errorf("step %d: %w (got %s)", i+1, err, bytes.TrimSpace(line))
			}
		case step.Send != nil:
			v, err := fill(step.Send, caps)
			if err != nil {
				return fmt.Errorf("step %d: %w", i+1, err)
			}
			b, _ := json.Marshal(v)
			if _, err := conn.Write(append(b, '\n')); err != nil {
				return fmt.Errorf("step %d: sending: %w", i+1, err)
			}
		case step.Close:
			return nil
		}
	}
	return nil
}

// match checks that got holds everything want says (a client may add fields),
// binding the "@name" strings of want in caps.
func match(want, got any, caps map[string]any, at string) error {
	switch w := want.(type) {
	case string:
		if name, ok := strings.CutPrefix(w, "@"); ok {
			return bind(name, got, caps, at)
		}
	case map[string]any:
		return matchObject(w, got, caps, at)
	case []any:
		return matchList(w, got, caps, at)
	}
	if !reflect.DeepEqual(want, got) {
		return fmt.Errorf("%s: want %v, got %v", at, want, got)
	}
	return nil
}

// bind sets name to got, or checks it against what name already holds; two
// names never hold the same value.
func bind(name string, got any, caps map[string]any, at string) error {
	if prev, bound := caps[name]; bound {
		if !reflect.DeepEqual(prev, got) {
			return fmt.Errorf("%s: %v differs from the earlier %v", at, got, prev)
		}
		return nil
	}
	for other, v := range caps {
		if reflect.DeepEqual(v, got) {
			return fmt.Errorf("%s: %v repeats %s, it must be different", at, got, other)
		}
	}
	caps[name] = got
	return nil
}

func matchObject(want map[string]any, got any, caps map[string]any, at string) error {
	g, ok := got.(map[string]any)
	if !ok {
		return fmt.Errorf("%s: want an object, got %v", at, got)
	}
	for k, wv := range want {
		gv, ok := g[k]
		if !ok {
			return fmt.Errorf("%s: %q is missing", at, k)
		}
		if err := match(wv, gv, caps, at+"."+k); err != nil {
			return err
		}
	}
	return nil
}

func matchList(want []any, got any, caps map[string]any, at string) error {
	g, ok := got.([]any)
	if !ok || len(g) != len(want) {
		return fmt.Errorf("%s: want %v, got %v", at, want, got)
	}
	for i := range want {
		if err := match(want[i], g[i], caps, fmt.Sprintf("%s[%d]", at, i)); err != nil {
			return err
		}
	}
	return nil
}

// fill is v with every "@name" replaced by what recv bound.
func fill(v any, caps map[string]any) (any, error) {
	switch x := v.(type) {
	case string:
		if name, ok := strings.CutPrefix(x, "@"); ok {
			b, bound := caps[name]
			if !bound {
				return nil, fmt.Errorf("@%s is used before the client sent it", name)
			}
			return b, nil
		}
	case map[string]any:
		out := make(map[string]any, len(x))
		for k, e := range x {
			f, err := fill(e, caps)
			if err != nil {
				return nil, err
			}
			out[k] = f
		}
		return out, nil
	case []any:
		out := make([]any, len(x))
		for i, e := range x {
			f, err := fill(e, caps)
			if err != nil {
				return nil, err
			}
			out[i] = f
		}
		return out, nil
	}
	return v, nil
}

// compareOutput checks the client printed exactly the expected JSON lines.
func compareOutput(want []any, out []byte) error {
	var got []any
	for _, line := range bytes.Split(out, []byte("\n")) {
		if len(bytes.TrimSpace(line)) == 0 {
			continue
		}
		var v any
		if err := json.Unmarshal(line, &v); err != nil {
			return fmt.Errorf("the client printed a line that is not JSON: %q", line)
		}
		got = append(got, v)
	}
	for i := 0; i < len(want) || i < len(got); i++ {
		switch {
		case i >= len(got):
			return fmt.Errorf("the client printed %d lines, want %d: line %d is missing", len(got), len(want), i+1)
		case i >= len(want):
			return fmt.Errorf("the client printed %d lines, want %d: extra line %d is %v", len(got), len(want), i+1, got[i])
		case !reflect.DeepEqual(want[i], got[i]):
			return fmt.Errorf("client line %d: want %v, got %v", i+1, want[i], got[i])
		}
	}
	return nil
}
