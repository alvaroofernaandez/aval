package main

import (
	"bufio"
	"bytes"
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"text/tabwriter"
	"time"

	"github.com/charmbracelet/x/term"

	"github.com/alvaroofernaandez/aval/internal/agent/guard"
	"github.com/alvaroofernaandez/aval/internal/core/secrets"
	"github.com/alvaroofernaandez/aval/internal/i18n"
)

const secretsUsage = "usage: aval secrets set NAME | get NAME [--show] | list | rm NAME | import [FILE] | exec [--env dev|prod] [NAME[,NAME2]] -- cmd [args] | headers Header=NAME[,Header2=NAME2] | log [--limit N] | request NAME \"<why>\" | gen NAME [--length N] | capture NAME -- cmd [args] | scan | push dokploy [--url URL --app ID] [--env dev|prod]"

// secretsDeps is what the command needs from the machine: the keychain and the
// way a child process starts.
type secretsDeps struct {
	dir, home string // where the project manifest is looked up from, and the user home
	store     secrets.Store
	// exec replaces the process (both streams are terminals); spawn runs the
	// child as a child, so the parent can scrub its output.
	exec  func(path string, argv, env []string) error
	spawn func(path string, argv, env []string, in io.Reader, out, errw io.Writer) error
	// tty reports whether a writer is an interactive terminal.
	tty func(io.Writer) bool
	// langFlag is --lang; the language is resolved only to print a message.
	langFlag string
	log      string // the usage log; empty keeps none
}

func realSecretsDeps(langFlag string) secretsDeps {
	dir, _ := os.Getwd()
	home, _ := userHomeDir(os.Getenv)
	return secretsDeps{dir: dir, home: home, store: secrets.Default(), exec: execReplace, spawn: runChild, tty: isTerminal, langFlag: langFlag,
		log: secretsLogPath(os.Getenv, home)}
}

func (d secretsDeps) tr(c cmdIO) i18n.Translator { return i18n.New(usageLang(c.env, d.langFlag)) }

// errNotTerminal is a command that prints a secret, run with stdout captured.
var errNotTerminal = errors.New("refusing to print a secret: stdout is not a terminal")

// errEmptySecret is an empty line typed at a terminal: nothing is stored.
var errEmptySecret = errors.New("empty value: nothing stored")

// errCaptureTooLarge: the captured command wrote more than maxSecret bytes.
var errCaptureTooLarge = errors.New("captured output is over 1 MiB: nothing stored")

// secretsImport moves a .env file (default ./.env) into the keychain and the
// project manifest. The original is backed up redacted under ~/.aval-backup,
// outside the repository, then removed. It prints names, never values.
func secretsImport(args []string, c cmdIO, d secretsDeps) error {
	if len(args) > 1 {
		return newUsage(secretsUsage)
	}
	path := ".env"
	if len(args) == 1 {
		path = args[0]
	}
	if !filepath.IsAbs(path) {
		path = filepath.Join(d.dir, path)
	}
	backup := filepath.Join(d.home, ".aval-backup", "secrets", time.Now().UTC().Format("20060102T150405Z"))
	es, err := secrets.ImportEnv(d.store, secrets.ProjectRoot(d.dir), path, backup)
	for _, e := range es {
		fmt.Fprintln(c.stdout, e.Var)
	}
	return err
}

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
		return secretsList(c, d)
	case "rm":
		return secretsRm(sub[1:], d)
	case "import":
		return secretsImport(sub[1:], c, d)
	case "exec":
		return localizeExec(secretsExec(sub[1:], c, d), c, d)
	case "headers":
		return secretsHeaders(sub[1:], c, d)
	case "request":
		return secretsRequest(sub[1:], c, d)
	case "gen":
		return secretsGen(sub[1:], d)
	case "capture":
		return secretsCapture(sub[1:], c, d)
	case "scan":
		return secretsScan(sub[1:], c, d)
	case "log":
		return secretsLog(sub[1:], c, d)
	case "push":
		return secretsPush(sub[1:], c, d)
	}
	return newUsage(secretsUsage)
}

// localizeExec turns the refusals of exec, a pending name or a name of another
// environment, into the user's language.
func localizeExec(err error, c cmdIO, d secretsDeps) error {
	if pe := (*secrets.PendingError)(nil); errors.As(err, &pe) {
		return localizedError{err: err, text: d.tr(c).T("cli.secrets.pending", i18n.Args{"name": pe.Name})}
	}
	if ee := (*secrets.EnvError)(nil); errors.As(err, &ee) {
		return localizedError{err: err, text: d.tr(c).T("cli.secrets.otherenv", i18n.Args{"name": ee.Name, "env": ee.Env})}
	}
	return err
}

// secretsList prints the keychain names, never a value.
func secretsList(c cmdIO, d secretsDeps) error {
	names, err := d.store.List()
	for _, n := range names {
		fmt.Fprintln(c.stdout, n)
	}
	return err
}

func secretsRm(args []string, d secretsDeps) error {
	if len(args) != 1 {
		return newUsage(secretsUsage)
	}
	return d.store.Delete(args[0])
}

// secretsLog prints the last runs of `aval secrets exec`, newest last: time,
// session, command and secret names (default 50, --limit N).
func secretsLog(args []string, c cmdIO, d secretsDeps) error {
	limit := 50
	if len(args) == 2 && args[0] == "--limit" {
		n, err := strconv.Atoi(args[1])
		if err != nil || n < 1 {
			return newUsage(secretsUsage)
		}
		limit = n
	} else if len(args) != 0 {
		return newUsage(secretsUsage)
	}
	us, err := secrets.ReadUses(d.log, limit)
	if err != nil {
		return err
	}
	tw := tabwriter.NewWriter(c.stdout, 0, 0, 2, ' ', 0)
	fmt.Fprintln(tw, d.tr(c).T("cli.secrets.log.header", nil))
	for _, u := range us {
		fmt.Fprintf(tw, "%s\t%s\t%s\t%s\n", u.Time.Format(time.RFC3339), cmp.Or(u.Session, "-"), u.Command, strings.Join(u.Names, ","))
	}
	return tw.Flush()
}

// logUse appends this run to the usage log before the child starts, since
// exec replaces the process. A failure is said once on stderr and the command
// still runs.
func logUse(c cmdIO, d secretsDeps, cmd string, names []string) {
	if d.log == "" {
		return
	}
	u := secrets.Use{Time: time.Now(), Session: c.env("CLAUDE_CODE_SESSION_ID"), Command: filepath.Base(cmd), Names: names}
	if err := secrets.AppendUse(d.log, u); err != nil {
		fmt.Fprintln(c.stderr, d.tr(c).T("cli.secrets.log.failed", i18n.Args{"detail": err.Error()}))
	}
}

func secretsSet(args []string, c cmdIO, d secretsDeps) error {
	if len(args) != 1 || !secrets.ValidName(args[0]) {
		return newUsage(secretsUsage)
	}
	v, err := readSecretValue(c.stdin)
	if err != nil {
		return err
	}
	if err := d.store.Set(args[0], v); err != nil {
		return err
	}
	return clearPending(d, args[0])
}

// clearPending drops the pending mark of name once it has a value. A manifest
// that does not mark it, or cannot be read, is left alone.
func clearPending(d secretsDeps, name string) error {
	root := secrets.ProjectRoot(d.dir)
	es, err := secrets.LoadManifest(root)
	if err != nil || !slices.ContainsFunc(es, func(e secrets.Entry) bool { return e.Name == name && e.Pending != "" }) {
		return nil
	}
	return secrets.Record(root, name, "")
}

// secretsRequest marks NAME pending in the project manifest, with the reason,
// and tells the person on stderr how to store it. It stores no value.
func secretsRequest(args []string, c cmdIO, d secretsDeps) error {
	if len(args) != 2 || !secrets.ValidName(args[0]) || strings.TrimSpace(args[1]) == "" {
		return newUsage(secretsUsage)
	}
	if err := secrets.Record(secrets.ProjectRoot(d.dir), args[0], args[1]); err != nil {
		return err
	}
	fmt.Fprintln(c.stderr, d.tr(c).T("cli.secrets.requested", i18n.Args{"name": args[0]}))
	return nil
}

// secretsGen stores a random value of --length characters (default 32, 16 to
// 4096) from secrets.GenAlphabet under NAME. It prints nothing.
func secretsGen(args []string, d secretsDeps) error {
	n := 32
	if len(args) == 3 && args[1] == "--length" {
		n, _ = strconv.Atoi(args[2]) // not a number: 0, refused below
	} else if len(args) != 1 {
		n = 0
	}
	if n < 16 || n > 4096 || !secrets.ValidName(args[0]) {
		return newUsage(secretsUsage)
	}
	v, err := secrets.Generate(n)
	if err != nil {
		return err
	}
	return storeRecorded(d, args[0], v)
}

// secretsCapture runs the command after -- and stores its stdout under NAME,
// minus one trailing newline. Stdout never reaches the terminal; stderr passes
// through. A command that fails, or writes more than 1 MiB, stores nothing.
func secretsCapture(args []string, c cmdIO, d secretsDeps) error {
	if len(args) < 3 || args[1] != "--" || !secrets.ValidName(args[0]) {
		return newUsage(secretsUsage)
	}
	path, err := exec.LookPath(args[2])
	if err != nil {
		return err
	}
	var out capBuffer
	if err := d.spawn(path, args[2:], os.Environ(), c.stdin, &out, c.stderr); err != nil {
		return err
	}
	if out.over {
		return errCaptureTooLarge
	}
	v := strings.TrimSuffix(strings.TrimSuffix(out.String(), "\n"), "\r")
	return storeRecorded(d, args[0], v)
}

// capBuffer keeps up to maxSecret bytes and notes anything past that, while
// still accepting every write so the command is not cut off.
type capBuffer struct {
	bytes.Buffer
	over bool
}

const maxSecret = 1 << 20

func (b *capBuffer) Write(p []byte) (int, error) {
	if b.over || b.Len()+len(p) > maxSecret {
		b.over = true
		return len(p), nil
	}
	return b.Buffer.Write(p)
}

// storeRecorded stores v under name and records name in the project manifest
// without a pending mark.
func storeRecorded(d secretsDeps, name, v string) error {
	if err := d.store.Set(name, v); err != nil {
		return err
	}
	return secrets.Record(secrets.ProjectRoot(d.dir), name, "")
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
//
// When both stdout and stderr are terminals aval replaces itself with the
// command. Otherwise it stays as the parent and scrubs every stream that is not
// a terminal: an injected value is replaced by [secret:NAME] before the agent
// reading the pipe sees it.
func secretsExec(args []string, c cmdIO, d secretsDeps) error {
	runEnv, args, ok := execEnv(args)
	i := slices.Index(args, "--")
	if !ok || i < 0 || i > 1 || i == len(args)-1 {
		return newUsage(secretsUsage)
	}
	store, names, err := execNames(args[:i], runEnv, d)
	if err != nil {
		return err
	}
	env, err := secrets.ChildEnv(store, names, os.Environ())
	if err != nil {
		return err
	}
	// A {{secret-file:NAME}} file must be removed after the child exits, so
	// aval stays the parent whenever one exists. Files go first: a value that
	// happens to hold placeholder text is then never expanded again.
	argv, cleanup, err := secrets.ExpandFiles(store, args[i+1:])
	if err != nil {
		return err
	}
	defer cleanup()
	if argv, err = secrets.ExpandArgs(store, argv); err != nil {
		return err
	}
	path, err := exec.LookPath(argv[0])
	if err != nil {
		return err
	}
	logUse(c, d, args[i+1], secrets.InjectedNames(names, args[i+1:]))
	isTTY := func(w io.Writer) bool { return d.tty != nil && d.tty(w) }
	if isTTY(c.stdout) && isTTY(c.stderr) && !slices.ContainsFunc(args[i+1:], hasFilePlaceholder) {
		return d.exec(path, argv, env)
	}
	vs, err := secrets.Injected(store, names, args[i+1:])
	if err != nil {
		return err
	}
	return spawnScrubbed(path, argv, env, vs, c, d)
}

// execEnv takes --env dev|prod (or --env=prod) out of the words before --;
// dev when absent. Any other value is not ok.
func execEnv(args []string) (string, []string, bool) {
	env, rest := "dev", []string{}
	for k := 0; k < len(args); k++ {
		a := args[k]
		switch {
		case a == "--":
			return env, append(rest, args[k:]...), true
		case a == "--env" && k+1 < len(args):
			env, k = args[k+1], k+1
		case strings.HasPrefix(a, "--env="):
			env = a[len("--env="):]
		default:
			rest = append(rest, a)
			continue
		}
		if !slices.Contains(secrets.Envs, env) {
			return "", nil, false
		}
	}
	return env, rest, true
}

// execNames returns the names exec injects in env, the given list or else the
// manifest's entries of env, and the store that refuses every name the
// manifest marks pending or lists only under another environment. The
// manifest is required only when it supplies the names.
func execNames(list []string, env string, d secretsDeps) (secrets.Store, []string, error) {
	es, err := secrets.LoadManifest(secrets.ProjectRoot(d.dir))
	if err != nil && len(list) == 0 {
		return nil, nil, err
	}
	names := secrets.Exprs(secrets.ForEnv(es, env))
	if len(list) == 1 {
		names = strings.Split(list[0], ",")
	}
	return secrets.RefuseEnv(secrets.RefusePending(d.store, es), es, env), names, nil
}

func hasFilePlaceholder(a string) bool { return strings.Contains(a, "{{secret-file:") }

// spawnScrubbed runs the command as a child and scrubs vs from every stream
// that is not a terminal. A value too short to scrub safely is named on stderr.
func spawnScrubbed(path string, argv, env []string, vs []secrets.Value, c cmdIO, d secretsDeps) (err error) {
	for _, v := range vs {
		if len(v.Value) < secrets.MinScrubLen {
			fmt.Fprintf(c.stderr, "aval: secret %s is shorter than %d bytes: not scrubbed from the output\n", v.Name, secrets.MinScrubLen)
		}
	}
	var scrubbers []io.Closer
	wrap := func(w io.Writer) io.Writer {
		if d.tty != nil && d.tty(w) {
			return w
		}
		sc := secrets.NewScrubber(w, vs)
		scrubbers = append(scrubbers, sc)
		return sc
	}
	out, errw := wrap(c.stdout), wrap(c.stderr)
	defer func() { // flush the held-back tails
		for _, sc := range scrubbers {
			if cerr := sc.Close(); err == nil {
				err = cerr
			}
		}
	}()
	return d.spawn(path, argv, env, c.stdin, out, errw)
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

// readSecretValue reads one line. From a terminal it reads with echo off, so
// nothing typed shows even before the prompt, and refuses an empty line; piped
// stdin is read as it comes, an empty value included.
func readSecretValue(stdin io.Reader) (string, error) {
	if f, ok := stdin.(*os.File); ok && term.IsTerminal(f.Fd()) {
		st, err := term.GetState(f.Fd())
		if err != nil {
			return "", err
		}
		// A signal kills the process before ReadPassword's own restore runs.
		sig, done := make(chan os.Signal, 1), make(chan struct{})
		signal.Notify(sig, os.Interrupt, syscall.SIGTERM)
		defer func() { signal.Stop(sig); close(done) }()
		go func() {
			select {
			case <-sig:
				_ = term.Restore(f.Fd(), st)
				os.Exit(130)
			case <-done:
			}
		}()
		b, err := term.ReadPassword(f.Fd())
		if err != nil {
			return "", err
		}
		if len(b) == 0 {
			return "", errEmptySecret
		}
		return string(b), nil
	}
	v, err := bufio.NewReader(io.LimitReader(stdin, 1<<20)).ReadString('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return "", err
	}
	return strings.TrimRight(v, "\r\n"), nil
}

// secretsLogPath is the usage log `aval secrets exec` appends to.
func secretsLogPath(getenv func(string) string, home string) string {
	return filepath.Join(filepath.Dir(guard.AllowPath(getenv, home)), "secrets.log")
}
