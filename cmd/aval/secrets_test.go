package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"slices"
	"strings"
	"testing"

	"github.com/alvaroofernaandez/aval/internal/core/secrets"
)

type secretsRig struct {
	store      *secrets.Memory
	out, errb  bytes.Buffer
	execPath   string
	execArgv   []string
	execEnv    []string
	execCalled bool
	tty        bool
	env        map[string]string
	log        string
}

func (r *secretsRig) run(stdin string, args ...string) error {
	d := secretsDeps{
		store: r.store,
		exec: func(path string, argv, env []string) error {
			r.execCalled, r.execPath, r.execArgv, r.execEnv = true, path, argv, env
			return nil
		},
		tty: func(io.Writer) bool { return r.tty },
		log: r.log,
	}
	c := cmdIO{stdin: strings.NewReader(stdin), stdout: &r.out, stderr: &r.errb, env: func(k string) string { return r.env[k] }}
	return runSecrets(args, c, d)
}

func newRig() *secretsRig { return &secretsRig{store: secrets.NewMemory()} }

const sentinel = "tok-SENTINEL-123"

func TestSecretsSetReadsStdinAndNeverEchoes(t *testing.T) {
	r := newRig()
	if err := r.run(sentinel+"\n", "set", "GH_TOKEN"); err != nil {
		t.Fatal(err)
	}
	if v, _ := r.store.Get("GH_TOKEN"); v != sentinel {
		t.Errorf("stored %q, want the value without its newline", v)
	}
	if strings.Contains(r.out.String()+r.errb.String(), sentinel) {
		t.Error("set echoed the value")
	}
}

func TestSecretsGetWithoutShowPrintsNothing(t *testing.T) {
	r := newRig()
	_ = r.store.Set("K", sentinel)
	if err := r.run("", "get", "K"); err != nil {
		t.Fatal(err)
	}
	if r.out.Len()+r.errb.Len() != 0 {
		t.Errorf("get without --show wrote %q %q", r.out.String(), r.errb.String())
	}
	if err := r.run("", "get", "MISSING"); !errors.Is(err, secrets.ErrNotFound) {
		t.Errorf("missing: err = %v, want ErrNotFound", err)
	}
	r.tty = true
	if err := r.run("", "get", "K", "--show"); err != nil || r.out.String() != sentinel+"\n" {
		t.Errorf("--show: %q, %v", r.out.String(), err)
	}
}

// A secret never goes to a pipe or a file, whatever the caller: only a person
// at a terminal reads one. The Claude Code headersHelper is the one exception
// (it is not a terminal, it sets CLAUDE_CODE_MCP_SERVER_NAME), for headers only.
func TestSecretsPrintingRefusesWithoutATerminal(t *testing.T) {
	cases := []struct {
		name string
		args []string
		env  map[string]string
	}{
		{"get --show", []string{"get", "K", "--show"}, nil},
		{"headers", []string{"headers", "Authorization=K"}, nil},
		{"headers with an empty server name", []string{"headers", "Authorization=K"}, map[string]string{"CLAUDE_CODE_MCP_SERVER_NAME": ""}},
		{"get --show is no helper", []string{"get", "K", "--show"}, map[string]string{"CLAUDE_CODE_MCP_SERVER_NAME": "github"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r := newRig()
			r.env = c.env
			_ = r.store.Set("K", sentinel)
			if err := r.run("", c.args...); !errors.Is(err, errNotTerminal) {
				t.Errorf("err = %v, want errNotTerminal", err)
			}
			if r.out.Len() != 0 {
				t.Errorf("a refused command wrote %q", r.out.String())
			}
		})
	}
}

func TestSecretsHeadersWorksForTheClaudeCodeHelper(t *testing.T) {
	r := newRig()
	r.env = map[string]string{"CLAUDE_CODE_MCP_SERVER_NAME": "github"} // stdout is a pipe, as Claude Code runs it
	_ = r.store.Set("api.Authorization", "Bearer "+sentinel)
	if err := r.run("", "headers", "Authorization=api.Authorization"); err != nil {
		t.Fatal(err)
	}
	var got map[string]string
	if err := json.Unmarshal(r.out.Bytes(), &got); err != nil || got["Authorization"] != "Bearer "+sentinel {
		t.Errorf("helper output = %q, %v", r.out.String(), err)
	}
}

func TestSecretsListAndRm(t *testing.T) {
	r := newRig()
	_ = r.store.Set("B", "2")
	_ = r.store.Set("A", "1")
	if err := r.run("", "list"); err != nil || r.out.String() != "A\nB\n" {
		t.Errorf("list = %q, %v", r.out.String(), err)
	}
	if err := r.run("", "rm", "A"); err != nil {
		t.Fatal(err)
	}
	if _, err := r.store.Get("A"); !errors.Is(err, secrets.ErrNotFound) {
		t.Error("rm did not delete")
	}
}

func TestSecretsExecPutsTheValueOnlyInTheChildEnv(t *testing.T) {
	r := newRig()
	r.tty = true // both streams are terminals: the process is replaced
	_ = r.store.Set("A", "1")
	_ = r.store.Set("B", "2")
	if err := r.run("", "exec", "A,B", "--", "echo", "hi"); err != nil {
		t.Fatal(err)
	}
	if !r.execCalled || !slices.Equal(r.execArgv, []string{"echo", "hi"}) {
		t.Errorf("exec argv = %v", r.execArgv)
	}
	if !slices.Contains(r.execEnv, "A=1") || !slices.Contains(r.execEnv, "B=2") {
		t.Errorf("env lacks the secrets: %v", r.execEnv)
	}
	r = newRig()
	if err := r.run("", "exec", "NOPE", "--", "echo"); !errors.Is(err, secrets.ErrNotFound) || r.execCalled {
		t.Errorf("missing secret: err = %v, exec called = %v; want ErrNotFound and no exec", err, r.execCalled)
	}
}

func TestSecretsUsageErrors(t *testing.T) {
	for _, args := range [][]string{nil, {"bogus"}, {"set"}, {"exec", "A"}, {"exec", "A", "--"}, {"set", "bad name"}} {
		if err := newRig().run("v", args...); err == nil {
			t.Errorf("%v: want an error", args)
		}
	}
}

func TestSecretsHeadersPrintsAJSONObjectFromTheKeychain(t *testing.T) {
	r := newRig()
	r.tty = true
	_ = r.store.Set("api.Authorization", "Bearer "+sentinel)
	_ = r.store.Set("api.X-Key", "k")
	if err := r.run("", "headers", "Authorization=api.Authorization,X-Key=api.X-Key"); err != nil {
		t.Fatal(err)
	}
	var got map[string]string
	if err := json.Unmarshal(r.out.Bytes(), &got); err != nil {
		t.Fatalf("stdout is not a JSON object: %q", r.out.String())
	}
	if got["Authorization"] != "Bearer "+sentinel || got["X-Key"] != "k" || len(got) != 2 {
		t.Errorf("headers = %v", got)
	}
}

func TestSecretsHeadersErrors(t *testing.T) {
	r := newRig()
	r.tty = true
	if err := r.run("", "headers", "Authorization=missing"); !errors.Is(err, secrets.ErrNotFound) || r.out.Len() != 0 {
		t.Errorf("missing secret: err = %v, out = %q; want ErrNotFound and no output", err, r.out.String())
	}
	for _, args := range [][]string{{"headers"}, {"headers", "NoEquals"}, {"headers", "=x"}, {"headers", "bad name=x"}} {
		r := newRig()
		r.tty = true
		if err := r.run("", args...); err == nil {
			t.Errorf("%v: want an error", args)
		}
	}
}

func TestSecretsExecExpandsPlaceholdersInTheChildArgv(t *testing.T) {
	r := newRig()
	r.tty = true
	_ = r.store.Set("srv.token", sentinel)
	if err := r.run("", "exec", "--", "echo", "--token={{secret:srv.token}}", "plain"); err != nil {
		t.Fatal(err)
	}
	if want := []string{"echo", "--token=" + sentinel, "plain"}; !slices.Equal(r.execArgv, want) {
		t.Errorf("exec argv = %v, want %v (no mapping list is allowed)", r.execArgv, want)
	}
	r = newRig()
	if err := r.run("", "exec", "--", "echo", "{{secret:nope}}"); !errors.Is(err, secrets.ErrNotFound) || r.execCalled {
		t.Errorf("unknown name: err = %v, exec called = %v; want ErrNotFound and no exec", err, r.execCalled)
	}
}
