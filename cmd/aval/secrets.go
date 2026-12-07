package main

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"slices"
	"strings"

	"github.com/alvaroofernaandez/aval/internal/core/secrets"
)

const secretsUsage = "usage: aval secrets set NAME | get NAME [--show] | list | rm NAME | exec [NAME[,NAME2]] -- cmd [args] | headers Header=NAME[,Header2=NAME2]"

// secretsDeps is what the command needs from the machine: the keychain and the
// way a child process starts.
type secretsDeps struct {
	store secrets.Store
	exec  func(path string, argv, env []string) error
	// tty reports whether a writer is an interactive terminal.
	tty func(io.Writer) bool
}

func realSecretsDeps() secretsDeps {
	return secretsDeps{store: secrets.Default(), exec: execReplace, tty: isTerminal}
}

// errNotTerminal is a command that prints a secret, run with stdout captured.
var errNotTerminal = errors.New("refusing to print a secret: stdout is not a terminal")

// runSecrets runs `aval secrets <sub>`. It never writes a value except for
// `get --show`.
func runSecrets(sub []string, c cmdIO, d secretsDeps) error {
	if len(sub) == 0 {
		return newUsage(secretsUsage)
	}
	switch sub[0] {
	case "set":
		return secretsSet(sub[1:], c, d)
	case "get":
		return secretsGet(sub[1:], c, d)
	case "list":
		names, err := d.store.List()
		for _, n := range names {
			fmt.Fprintln(c.stdout, n)
		}
		return err
	case "rm":
		if len(sub) != 2 {
			return newUsage(secretsUsage)
		}
		return d.store.Delete(sub[1])
	case "exec":
		return secretsExec(sub[1:], d)
	case "headers":
		return secretsHeaders(sub[1:], c, d)
	}
	return newUsage(secretsUsage)
}

func secretsSet(args []string, c cmdIO, d secretsDeps) error {
	if len(args) != 1 || !secrets.ValidName(args[0]) {
		return newUsage(secretsUsage)
	}
	v, err := bufio.NewReader(io.LimitReader(c.stdin, 1<<20)).ReadString('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return err
	}
	return d.store.Set(args[0], strings.TrimRight(v, "\r\n"))
}

func secretsGet(args []string, c cmdIO, d secretsDeps) error {
	show := slices.Contains(args, "--show")
	args = slices.DeleteFunc(slices.Clone(args), func(a string) bool { return a == "--show" })
	if len(args) != 1 {
		return newUsage(secretsUsage)
	}
	if show && !(d.tty != nil && d.tty(c.stdout)) {
		return errNotTerminal
	}
	v, err := d.store.Get(args[0])
	if err == nil && show {
		fmt.Fprintln(c.stdout, v)
	}
	return err
}

// secretsExec runs a command with secrets injected. Every {{secret:NAME}} in
// the command's argv is expanded to the secret's value, whatever the command:
// that is documented behaviour, not limited to arguments aval wrote itself.
func secretsExec(args []string, d secretsDeps) error {
	i := slices.Index(args, "--")
	if i < 0 || i > 1 || i == len(args)-1 {
		return newUsage(secretsUsage)
	}
	var names []string
	if i == 1 {
		names = strings.Split(args[0], ",")
	}
	env, err := secrets.ChildEnv(d.store, names, os.Environ())
	if err != nil {
		return err
	}
	argv, err := secrets.ExpandArgs(d.store, args[i+1:])
	if err != nil {
		return err
	}
	path, err := exec.LookPath(argv[0])
	if err != nil {
		return err
	}
	return d.exec(path, argv, env)
}

// secretsHeaders is the headersHelper of an http/sse MCP server: it prints the
// JSON object Claude Code reads, one header per Header=NAME mapping. Claude
// Code runs it with stdout on a pipe and sets CLAUDE_CODE_MCP_SERVER_NAME, so
// that variable is accepted in place of a terminal. Anything else is refused.
func secretsHeaders(args []string, c cmdIO, d secretsDeps) error {
	if len(args) != 1 {
		return newUsage(secretsUsage)
	}
	if c.env("CLAUDE_CODE_MCP_SERVER_NAME") == "" && !(d.tty != nil && d.tty(c.stdout)) {
		return errNotTerminal
	}
	headers := map[string]string{}
	for _, m := range strings.Split(args[0], ",") {
		h, name, ok := strings.Cut(m, "=")
		if !ok || !secrets.ValidName(h) {
			return newUsage(secretsUsage)
		}
		v, err := d.store.Get(name)
		if err != nil {
			return err
		}
		headers[h] = v
	}
	enc := json.NewEncoder(c.stdout)
	enc.SetEscapeHTML(false)
	return enc.Encode(headers)
}
