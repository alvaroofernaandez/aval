// Package jobs runs work that must outlive the chat that started it: a long
// build, a server, a watcher. A job is a supervisor process, started detached,
// that runs the command with its output in a log and records how it ended.
// Closing the chat, relaying it or killing the runtime leaves the job alone.
//
// A job lives in Dir/<id>/: meta.json, pid, out.log, exit.json once it ended
// and one cursor-<chain> file per chain that tails it.
package jobs

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"time"

	"github.com/alvaroofernaandez/aval/internal/relay"
)

// Errors a caller tells apart with errors.Is.
var (
	ErrBadID   = errors.New("jobs: id is not a job id")
	ErrUnknown = errors.New("jobs: no such job")
	ErrNoArgv  = errors.New("jobs: nothing to run")
	ErrBadName = errors.New("jobs: chain is not a safe file name")
)

var (
	idShape    = regexp.MustCompile(`^j[0-9a-f]{8}$`)
	chainShape = regexp.MustCompile(`^[A-Za-z0-9_-][A-Za-z0-9_.-]{0,63}$`)
)

const (
	maxTail = 64 << 10 // what one tail returns at most
	maxRead = 4 << 20  // what Output returns at most
	// startGrace is how long a job without a pid file counts as starting.
	startGrace = 2 * time.Second
)

// Meta is what a job was started with.
type Meta struct {
	ID      string    `json:"id"`
	Argv    []string  `json:"argv"`
	Cwd     string    `json:"cwd"`
	Started time.Time `json:"started"`
}

// Status is Meta plus where the job is now.
type Status struct {
	Meta
	State relay.JobState `json:"-"`
	Name  string         `json:"state"`     // running, finished or lost
	Exit  *int           `json:"exit_code"` // set once finished
}

type exitRecord struct {
	Code   int  `json:"code"`
	Killed bool `json:"killed,omitempty"`
}

// Manager keeps the jobs under Dir.
type Manager struct {
	Dir string
	// Supervisor is the argv prefix that starts a supervisor: the process that
	// runs Manager.Supervise(id). aval passes itself.
	Supervisor []string
	Now        func() time.Time
	Alive      func(pid int) bool // nil: the operating system's answer
}

func (m Manager) now() time.Time {
	if m.Now != nil {
		return m.Now()
	}
	return time.Now()
}

func (m Manager) alive(pid int) bool {
	if m.Alive != nil {
		return m.Alive(pid)
	}
	return processAlive(pid)
}

func (m Manager) dir(id string) (string, error) {
	if !idShape.MatchString(id) {
		return "", ErrBadID
	}
	return filepath.Join(m.Dir, id), nil
}

// Run starts argv as a detached job in cwd and returns at once.
func (m Manager) Run(argv []string, cwd string) (Meta, error) {
	if len(argv) == 0 || argv[0] == "" {
		return Meta{}, ErrNoArgv
	}
	var b [4]byte
	if _, err := rand.Read(b[:]); err != nil {
		return Meta{}, err
	}
	meta := Meta{ID: "j" + hex.EncodeToString(b[:]), Argv: argv, Cwd: cwd, Started: m.now()}
	dir := filepath.Join(m.Dir, meta.ID)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return Meta{}, err
	}
	if err := writeJSON(filepath.Join(dir, "meta.json"), meta); err != nil {
		return Meta{}, err
	}
	cmd := exec.Command(m.Supervisor[0], append(slices.Clone(m.Supervisor[1:]), meta.ID)...)
	detach(cmd)
	if err := cmd.Start(); err != nil {
		return Meta{}, err
	}
	// A short-lived caller leaves the supervisor to init; a long-lived one
	// (the MCP server) must reap it.
	go func() { _ = cmd.Wait() }()
	return meta, os.WriteFile(filepath.Join(dir, "pid"), []byte(strconv.Itoa(cmd.Process.Pid)), 0o600)
}

// Supervise runs job id to its end and records how it ended. It is the body
// of the supervisor process.
func (m Manager) Supervise(id string) error {
	dir, err := m.dir(id)
	if err != nil {
		return err
	}
	var meta Meta
	if err := readJSON(filepath.Join(dir, "meta.json"), &meta); err != nil {
		return err
	}
	log, err := os.OpenFile(filepath.Join(dir, "out.log"), os.O_WRONLY|os.O_CREATE|os.O_APPEND, 0o600)
	if err != nil {
		return err
	}
	defer log.Close()
	cmd := exec.Command(meta.Argv[0], meta.Argv[1:]...)
	cmd.Dir, cmd.Stdout, cmd.Stderr = meta.Cwd, log, log
	code := 0
	if err := cmd.Run(); err != nil {
		var ee *exec.ExitError
		if errors.As(err, &ee) {
			code = ee.ExitCode()
		} else {
			code = 127 // it never started
			_, _ = log.WriteString("aval job: " + err.Error() + "\n")
		}
	}
	return writeExit(dir, exitRecord{Code: code})
}

// writeExit records the end of a job unless an end is already recorded.
func writeExit(dir string, rec exitRecord) error {
	raw, err := json.Marshal(rec)
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".tmp-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	_, werr := tmp.Write(raw)
	if cerr := tmp.Close(); werr == nil {
		werr = cerr
	}
	if werr != nil {
		return werr
	}
	if err := os.Link(tmp.Name(), filepath.Join(dir, "exit.json")); err != nil && !errors.Is(err, fs.ErrExist) {
		return err
	}
	return nil
}

// Status reports job id.
func (m Manager) Status(id string) (Status, error) {
	dir, err := m.dir(id)
	if err != nil {
		return Status{}, err
	}
	var st Status
	if err := readJSON(filepath.Join(dir, "meta.json"), &st.Meta); errors.Is(err, fs.ErrNotExist) {
		return Status{}, ErrUnknown
	} else if err != nil {
		return Status{}, err
	}
	var rec exitRecord
	switch err := readJSON(filepath.Join(dir, "exit.json"), &rec); {
	case err == nil:
		st.State, st.Name, st.Exit = relay.JobFinished, "finished", &rec.Code
	case !errors.Is(err, fs.ErrNotExist):
		return Status{}, err
	case m.running(dir, st.Started):
		st.State, st.Name = relay.JobRunning, "running"
	default:
		st.State, st.Name = relay.JobLost, "lost"
	}
	return st, nil
}

// running reports whether the supervisor of the job in dir is there.
func (m Manager) running(dir string, started time.Time) bool {
	raw, err := os.ReadFile(filepath.Join(dir, "pid"))
	if err != nil {
		return m.now().Sub(started) < startGrace // Run has not written it yet
	}
	pid, err := strconv.Atoi(string(raw))
	return err == nil && m.alive(pid)
}

// List reports every job, oldest first.
func (m Manager) List() ([]Status, error) {
	ents, err := os.ReadDir(m.Dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var out []Status
	for _, e := range ents {
		if st, err := m.Status(e.Name()); err == nil {
			out = append(out, st)
		}
	}
	slices.SortFunc(out, func(a, b Status) int { return a.Started.Compare(b.Started) })
	return out, nil
}

// Tail returns the output of job id that chain has not read yet, at most
// maxTail bytes, redacted, and moves the chain's cursor past it. A running
// job's partial last line waits for its newline.
func (m Manager) Tail(id, chain string) (string, error) {
	dir, err := m.dir(id)
	if err != nil {
		return "", err
	}
	if !chainShape.MatchString(chain) {
		return "", ErrBadName
	}
	st, err := m.Status(id)
	if err != nil {
		return "", err
	}
	cursor := filepath.Join(dir, "cursor-"+chain)
	off := 0
	if raw, err := os.ReadFile(cursor); err == nil {
		off, _ = strconv.Atoi(string(raw))
	}
	chunk, err := readAt(filepath.Join(dir, "out.log"), off, maxTail)
	if err != nil {
		return "", err
	}
	if st.State != relay.JobFinished || len(chunk) == maxTail {
		if i := bytes.LastIndexByte(chunk, '\n'); i >= 0 {
			chunk = chunk[:i+1]
		} else if len(chunk) < maxTail {
			chunk = nil
		}
	}
	if len(chunk) == 0 {
		return "", nil
	}
	if err := os.WriteFile(cursor, []byte(strconv.Itoa(off+len(chunk))), 0o600); err != nil {
		return "", err
	}
	return relay.Redact(string(chunk)), nil
}

// Output returns the output of job id from the start, redacted, without a
// cursor.
func (m Manager) Output(id string) (string, error) {
	dir, err := m.dir(id)
	if err != nil {
		return "", err
	}
	if _, err := m.Status(id); err != nil {
		return "", err
	}
	chunk, err := readAt(filepath.Join(dir, "out.log"), 0, maxRead)
	return relay.Redact(string(chunk)), err
}

// Kill stops job id and everything it started, and records it as ended.
func (m Manager) Kill(id string) error {
	st, err := m.Status(id)
	if err != nil {
		return err
	}
	dir := filepath.Join(m.Dir, id)
	if st.State == relay.JobRunning {
		raw, err := os.ReadFile(filepath.Join(dir, "pid"))
		if err != nil {
			return err
		}
		pid, err := strconv.Atoi(string(raw))
		if err != nil {
			return err
		}
		if err := killTree(pid); err != nil && m.alive(pid) {
			return err
		}
	}
	return writeExit(dir, exitRecord{Code: -1, Killed: true})
}

// Ledger is the jobs as the relay's work register: what is running, what
// finished and what the supervisor lost.
func (m Manager) Ledger() relay.Ledger {
	all, _ := m.List()
	var events []relay.Event
	var alive []string
	for _, st := range all {
		events = append(events, relay.Event{JobID: st.ID, Kind: "job", Finished: st.State == relay.JobFinished})
		if st.State == relay.JobRunning {
			alive = append(alive, st.ID)
		}
	}
	return relay.Replay(events).Reconcile(alive)
}

func readAt(path string, off, limit int) ([]byte, error) {
	f, err := os.Open(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer f.Close()
	buf := make([]byte, limit)
	n, err := f.ReadAt(buf, int64(off))
	if err != nil && n == 0 && !errors.Is(err, io.EOF) {
		return nil, err
	}
	return buf[:n], nil
}

func writeJSON(path string, v any) error {
	raw, err := json.Marshal(v)
	if err != nil {
		return err
	}
	return os.WriteFile(path, raw, 0o600)
}

func readJSON(path string, v any) error {
	raw, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	return json.Unmarshal(raw, v)
}
