//go:build ptybench && !windows

// The #11 bench: go test -tags ptybench -run TestPTYBench -v -count=1 ./internal/term/pty/
// Each target gets the same protocol: its client runs in a PTY the bench
// types into, so every hop a person's keystroke takes is in the number.
package pty

import (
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
	if client.Env == nil { // tmux and hc; the aval client already carries its role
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
	if err := scr.run("PTY_HELPER=keyecho PTYBENCH_SINK="+os.Getenv("PTYBENCH_SINK")+" "+os.Args[0]+" '-test.run=^$'\r", "KEYS"); err != nil {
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
	d := helperCmd("daemon", "PTY_SOCK="+sock)
	if err := d.Start(); err != nil {
		return nil, nil, nil, err
	}
	cleanup := func() { d.Process.Kill(); d.Wait() }
	if err := waitFor(func() bool { _, err := os.Stat(sock); return err == nil }); err != nil {
		cleanup()
		return nil, nil, nil, err
	}
	return helperCmd("client", "PTY_SOCK="+sock), []int{d.Process.Pid}, cleanup, nil
}

func startTmux(t *testing.T) (*exec.Cmd, []int, func(), error) {
	dir := t.TempDir() // holds the socket too, so nothing is left in tmux's own dir
	conf := filepath.Join(dir, "tmux.conf")
	if err := os.WriteFile(conf, []byte("set -g status off\n"), 0o600); err != nil {
		return nil, nil, nil, err
	}
	tm := func(args ...string) *exec.Cmd {
		return exec.Command("tmux", append([]string{"-S", filepath.Join(dir, "sock"), "-f", conf}, args...)...)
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
