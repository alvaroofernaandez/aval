//go:build ptybench && !windows

// The #11 bench: go test -tags ptybench -run TestPTYBench -v -count=1 ./internal/term/pty/
// Each target gets the same protocol: its client runs in a PTY the bench
// types into, so every hop a person's keystroke takes is in the number.
package pty

import (
	"bytes"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/charmbracelet/x/term"
	"github.com/creack/pty"
)

var (
	benchJSON    = flag.String("ptybench.json", "", "also write the results as JSON to this file")
	benchSamples = flag.Int("ptybench.samples", 1000, "key-to-echo samples per target")
	benchGap     = flag.Duration("ptybench.gap", 10*time.Millisecond, "pause between keys, like typing")
)

const (
	burstBytes = 10 << 20
	idleWindow = 10 * time.Second
)

func init() {
	helperRoles["daemon"] = benchDaemon
	helperRoles["client"] = benchClient
	helperRoles["keyecho"] = benchKeyEcho
}

// benchDaemon is the aval prototype server: one Session on /bin/sh, served
// raw over a unix socket. Throwaway: #13 owns the real socket API.
func benchDaemon() {
	s, err := Start(exec.Command("/bin/sh"), 1<<20, nil)
	if err != nil {
		panic(err)
	}
	ln, err := net.Listen("unix", os.Getenv("PTY_SOCK"))
	if err != nil {
		panic(err)
	}
	for {
		conn, err := ln.Accept()
		if err != nil {
			panic(err)
		}
		go func() {
			c := s.Attach(0)
			defer c.Close()
			go io.Copy(s, conn)
			for {
				data, err := c.Next(context.Background())
				if err != nil {
					return
				}
				if _, err := conn.Write(data); err != nil {
					return
				}
			}
		}()
	}
}

// benchClient is the minimal aval client: raw mode, bytes both ways.
func benchClient() {
	conn, err := net.Dial("unix", os.Getenv("PTY_SOCK"))
	if err != nil {
		panic(err)
	}
	if st, err := term.MakeRaw(os.Stdin.Fd()); err == nil {
		defer term.Restore(os.Stdin.Fd(), st)
	}
	go io.Copy(conn, os.Stdin)
	io.Copy(os.Stdout, conn)
}

// benchKeyEcho is the program typed into: raw mode, every key written back by
// the program itself (no tty echo); Ctrl-D ends it.
func benchKeyEcho() {
	if st, err := term.MakeRaw(os.Stdin.Fd()); err == nil {
		defer term.Restore(os.Stdin.Fd(), st)
	}
	os.Stdout.WriteString("KEYS\r\n")
	b := make([]byte, 1)
	for {
		if n, err := os.Stdin.Read(b); err != nil || n == 0 || b[0] == 4 {
			return
		}
		if os.Getenv("PTYBENCH_SINK") == "" {
			os.Stdout.Write(b)
		}
	}
}

type benchResult struct {
	Target      string  `json:"target"`
	Skipped     string  `json:"skipped,omitempty"`
	P50ms       float64 `json:"echo_p50_ms"`
	P95ms       float64 `json:"echo_p95_ms"`
	BurstMs     float64 `json:"burst_10mb_ms"`
	RSSKiB      int     `json:"server_rss_kib"`
	IdleCPU     float64 `json:"server_idle_cpu_pct"`
	Shared      bool    `json:"server_shared_with_other_terminals"`
	LoadBefore  string  `json:"load_before"`
	LoadAfter   string  `json:"load_after"`
	Samples     int     `json:"samples"`
	MachineArch string  `json:"arch"`
}

// target starts a server with one shell and returns the client command to
// attach to it, the server PIDs to measure, and a cleanup.
type target struct {
	name   string
	tool   string // must be on PATH, or the target is skipped
	shared bool
	start  func(t *testing.T) (client *exec.Cmd, pids []int, cleanup func(), err error)
}

func TestPTYBench(t *testing.T) {
	targets := []target{
		{name: "aval prototype", start: startAval},
		{name: "tmux", tool: "tmux", start: startTmux},
		{name: "Herdr (hc)", tool: "hc", shared: true, start: startHerdr},
	}
	var results []benchResult
	for _, tg := range targets {
		r := benchResult{Target: tg.name, Shared: tg.shared, MachineArch: runtime.GOOS + "/" + runtime.GOARCH}
		if tg.tool != "" {
			if _, err := exec.LookPath(tg.tool); err != nil {
				r.Skipped = tg.tool + " not on PATH"
				results = append(results, r)
				continue
			}
		}
		if err := runTarget(t, tg, &r); err != nil {
			r.Skipped = "failed: " + err.Error()
		}
		results = append(results, r)
	}
	report(t, results)
}

func runTarget(t *testing.T, tg target, r *benchResult) error {
	r.LoadBefore = loadAvg()
	defer func() { r.LoadAfter = loadAvg() }()
	client, pids, cleanup, err := tg.start(t)
	if err != nil {
		return err
	}
	defer cleanup()
	if client.Env == nil {
		client.Env = os.Environ()
	}
	client.Env = append(client.Env, "TERM=xterm-256color")
	ptmx, err := pty.StartWithSize(client, &pty.Winsize{Rows: 40, Cols: 120})
	if err != nil {
		return err
	}
	defer func() { client.Process.Kill(); client.Wait(); ptmx.Close() }()
	scr := newScreen(ptmx)

	if err := scr.run("echo RDY$((1+1))\r", "RDY2"); err != nil {
		return err
	}
	// The program typed into echoes each key itself, so only a key that made
	// the whole round trip can satisfy the wait.
	if err := scr.run("PTY_HELPER=keyecho PTYBENCH_SINK="+os.Getenv("PTYBENCH_SINK")+" "+os.Args[0]+"\r", "KEYS"); err != nil {
		return err
	}
	var lat []time.Duration
	for i := range *benchSamples + 20 {
		if i%60 == 59 {
			if err := scr.run("\r\n", "\n"); err != nil {
				return err
			}
		}
		<-time.After(*benchGap) // typing cadence, so the path is not kept hot
		mark := scr.mark()
		t0 := time.Now()
		ptmx.Write([]byte("x"))
		if err := scr.waitFrom(mark, "x"); err != nil {
			return fmt.Errorf("echo %d: %w", i, err)
		}
		if i >= 20 { // the first keys warm up the path
			lat = append(lat, time.Since(t0))
		}
	}
	slices.Sort(lat)
	r.Samples = len(lat)
	r.P50ms = ms(lat[len(lat)*50/100])
	r.P95ms = ms(lat[len(lat)*95/100])

	if err := scr.run("\x04echo OUT$((5+6))\r", "OUT11"); err != nil {
		return err
	}
	t0 := time.Now()
	burst := fmt.Sprintf("head -c %d /dev/zero | tr '\\0' x; echo; echo END$((3+4))\r", burstBytes)
	if err := scr.run(burst, "END7"); err != nil {
		return err
	}
	r.BurstMs = ms(time.Since(t0))

	cpu0, err := cpuTime(pids)
	if err != nil {
		return err
	}
	<-time.After(idleWindow) // the measurement window, not a synchronisation wait
	cpu1, err := cpuTime(pids)
	if err != nil {
		return err
	}
	r.IdleCPU = 100 * (cpu1 - cpu0).Seconds() / idleWindow.Seconds()
	r.RSSKiB, err = rss(pids)
	return err
}

func startAval(t *testing.T) (*exec.Cmd, []int, func(), error) {
	sock := filepath.Join(t.TempDir(), "s")
	env := append(os.Environ(), "PTY_SOCK="+sock)
	d := exec.Command(os.Args[0])
	d.Env = append(env, "PTY_HELPER=daemon")
	if err := d.Start(); err != nil {
		return nil, nil, nil, err
	}
	cleanup := func() { d.Process.Kill(); d.Wait() }
	if err := waitFor(func() bool { _, err := os.Stat(sock); return err == nil }); err != nil {
		cleanup()
		return nil, nil, nil, err
	}
	c := exec.Command(os.Args[0])
	c.Env = append(env, "PTY_HELPER=client")
	return c, []int{d.Process.Pid}, cleanup, nil
}

func startTmux(t *testing.T) (*exec.Cmd, []int, func(), error) {
	conf := filepath.Join(t.TempDir(), "tmux.conf")
	if err := os.WriteFile(conf, []byte("set -g status off\n"), 0o600); err != nil {
		return nil, nil, nil, err
	}
	sock := fmt.Sprintf("ptybench-%d", os.Getpid())
	tm := func(args ...string) *exec.Cmd {
		return exec.Command("tmux", append([]string{"-L", sock, "-f", conf}, args...)...)
	}
	if out, err := tm("new-session", "-d", "-x", "120", "-y", "40", "/bin/sh").CombinedOutput(); err != nil {
		return nil, nil, nil, fmt.Errorf("tmux new-session: %v: %s", err, out)
	}
	cleanup := func() { tm("kill-server").Run() }
	out, err := tm("display-message", "-p", "#{pid}").Output()
	pid, perr := strconv.Atoi(strings.TrimSpace(string(out)))
	if err != nil || perr != nil {
		cleanup()
		return nil, nil, nil, fmt.Errorf("tmux server pid: %v %v", err, perr)
	}
	return tm("attach"), []int{pid}, cleanup, nil
}

// startHerdr uses the person's live herdr-core: one throwaway terminal,
// killed and removed afterwards. Its server also serves every other terminal.
func startHerdr(t *testing.T) (*exec.Cmd, []int, func(), error) {
	name := fmt.Sprintf("ptybench-%d", os.Getpid())
	if out, err := exec.Command("hc", "run", "--bg", "--json", "--name", name, "--no-parent", "--no-notify", "/bin/sh").CombinedOutput(); err != nil {
		return nil, nil, nil, fmt.Errorf("hc run: %v: %s", err, out)
	}
	cleanup := func() { exec.Command("hc", "kill", name).Run(); exec.Command("hc", "rm", name).Run() }
	out, err := exec.Command("hc", "server", "status").Output()
	var st struct {
		PID    int `json:"pid"`
		Holder struct {
			PID int `json:"pid"`
		} `json:"holder"`
	}
	if err == nil {
		err = json.Unmarshal(out, &st)
	}
	if err != nil {
		cleanup()
		return nil, nil, nil, fmt.Errorf("hc server status: %w", err)
	}
	return exec.Command("hc", "attach", name), []int{st.PID, st.Holder.PID}, cleanup, nil
}

// screen accumulates what the client paints; keys is the client's keyboard.
type screen struct {
	keys io.Writer
	mu   sync.Mutex
	buf  []byte
	wake chan struct{}
	err  error
}

func newScreen(r io.ReadWriter) *screen {
	s := &screen{keys: r, wake: make(chan struct{})}
	go func() {
		b := make([]byte, 64<<10)
		for {
			n, err := r.Read(b)
			s.mu.Lock()
			s.buf = append(s.buf, b[:n]...)
			s.err = err
			close(s.wake)
			s.wake = make(chan struct{})
			s.mu.Unlock()
			if err != nil {
				return
			}
		}
	}()
	return s
}

func (s *screen) mark() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.buf)
}

func (s *screen) waitFrom(mark int, want string) error {
	deadline := time.After(60 * time.Second)
	for {
		s.mu.Lock()
		found := bytes.Contains(s.buf[mark:], []byte(want))
		wake, err := s.wake, s.err
		tail := s.buf[max(mark, len(s.buf)-120):]
		s.mu.Unlock()
		if found {
			return nil
		}
		if err != nil {
			return fmt.Errorf("client output ended waiting for %q: %w", want, err)
		}
		select {
		case <-wake:
		case <-deadline:
			return fmt.Errorf("no %q within 60s; tail %q", want, tail)
		}
	}
}

// run types keys and waits for want to be painted after them.
func (s *screen) run(keys, want string) error {
	mark := s.mark()
	if _, err := s.keys.Write([]byte(keys)); err != nil {
		return err
	}
	return s.waitFrom(mark, want)
}

func waitFor(ok func() bool) error {
	deadline := time.Now().Add(10 * time.Second)
	tick := time.NewTicker(5 * time.Millisecond)
	defer tick.Stop()
	for !ok() {
		if time.Now().After(deadline) {
			return fmt.Errorf("condition not met within 10s")
		}
		<-tick.C
	}
	return nil
}

func ms(d time.Duration) float64 { return float64(d.Microseconds()) / 1000 }

func ps(field string, pids []int) ([]string, error) {
	args := []string{"-o", field + "="}
	for _, p := range pids {
		args = append(args, "-p", strconv.Itoa(p))
	}
	cmd := exec.Command("ps", args...)
	cmd.Env = append(os.Environ(), "LC_ALL=C")
	out, err := cmd.Output()
	return strings.Fields(string(out)), err
}

func rss(pids []int) (int, error) {
	f, err := ps("rss", pids)
	total := 0
	for _, v := range f {
		n, _ := strconv.Atoi(v)
		total += n
	}
	return total, err
}

// cpuTime sums ps's cumulative CPU time ([[dd-]hh:]mm:ss.cc) of pids.
func cpuTime(pids []int) (time.Duration, error) {
	f, err := ps("time", pids)
	var total time.Duration
	for _, v := range f {
		var secs float64
		for _, part := range strings.Split(strings.ReplaceAll(v, "-", ":"), ":") {
			x, _ := strconv.ParseFloat(part, 64)
			secs = secs*60 + x
		}
		total += time.Duration(secs * float64(time.Second))
	}
	return total, err
}

func loadAvg() string {
	if b, err := os.ReadFile("/proc/loadavg"); err == nil {
		return strings.Join(strings.Fields(string(b))[:3], " ")
	}
	cmd := exec.Command("sysctl", "-n", "vm.loadavg")
	cmd.Env = append(os.Environ(), "LC_ALL=C")
	out, _ := cmd.Output()
	return strings.Trim(strings.TrimSpace(string(out)), "{} ")
}

func report(t *testing.T, rs []benchResult) {
	var b strings.Builder
	b.WriteString("| Target | echo p50 ms | echo p95 ms | 10 MB burst ms | server RSS MiB | idle CPU % | load 1/5/15 before -> after |\n|---|---|---|---|---|---|---|\n")
	for _, r := range rs {
		if r.Skipped != "" {
			fmt.Fprintf(&b, "| %s | SKIPPED: %s | | | | | |\n", r.Target, r.Skipped)
			continue
		}
		shared := ""
		if r.Shared {
			shared = " (shared)"
		}
		fmt.Fprintf(&b, "| %s | %.2f | %.2f | %.0f | %.1f%s | %.2f%s | %s -> %s |\n", r.Target, r.P50ms, r.P95ms, r.BurstMs,
			float64(r.RSSKiB)/1024, shared, r.IdleCPU, shared, r.LoadBefore, r.LoadAfter)
	}
	t.Log("\n" + b.String())
	if *benchJSON != "" {
		out, _ := json.MarshalIndent(rs, "", "  ")
		if err := os.WriteFile(*benchJSON, out, 0o644); err != nil {
			t.Error(err)
		}
	}
}
