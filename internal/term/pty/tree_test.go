package pty

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"
)

func init() {
	helperRoles["exit3"] = func() { fmt.Println("bye"); os.Exit(3) }
	helperRoles["tree"] = treeRole
	helperRoles["idle"] = func() { <-time.After(time.Minute) }
}

// treeRole starts an idle child, prints child=<pid> and waits: Kill must end
// both, as a terminal's close ends the agent and what it started.
func treeRole() {
	c := helperCmd("idle")
	if err := c.Start(); err != nil {
		fmt.Println("start:", err)
		return
	}
	fmt.Printf("child=%d\n", c.Process.Pid)
	<-time.After(time.Minute)
}

func TestPtyContractExitCodeIsTheProgramStatus(t *testing.T) {
	p, err := startPty(helperCmd("exit3"), 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = p.Close() })
	out := collect(p)
	out.waitFor(t, "bye")
	_ = p.Wait()
	if got := p.ExitCode(); got != 3 {
		t.Errorf("ExitCode = %d, want 3", got)
	}
}

func TestPtyContractKillEndsTheProgramsChildren(t *testing.T) {
	p, err := startPty(helperCmd("tree"), 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = p.Kill(); _ = p.Close() })
	out := collect(p)
	out.waitFor(t, "\n")
	deadline := time.Now().Add(contractWait)
	var pid int
	for pid == 0 {
		if _, rest, ok := strings.Cut(out.text(), "child="); ok {
			if line, _, ok := strings.Cut(rest, "\n"); ok {
				pid, _ = strconv.Atoi(strings.TrimSpace(line))
			}
		}
		if time.Now().After(deadline) {
			t.Fatalf("no child pid in %q", out.text())
		}
		<-time.After(10 * time.Millisecond)
	}
	if err := p.Kill(); err != nil {
		t.Fatal(err)
	}
	_ = p.Wait()
	for alive(pid) {
		if time.Now().After(deadline) {
			t.Fatalf("child %d still runs after Kill", pid)
		}
		<-time.After(10 * time.Millisecond)
	}
}
