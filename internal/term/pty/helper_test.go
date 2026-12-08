package pty

import (
	"os"
	"os/exec"
	"testing"
)

// helperRoles are programs the test binary plays when re-executed with
// PTY_HELPER set, so the tests need no shell script.
var helperRoles = map[string]func(){}

func TestMain(m *testing.M) {
	if role, ok := helperRoles[os.Getenv("PTY_HELPER")]; ok {
		role()
		os.Exit(0)
	}
	os.Exit(m.Run())
}

// helperCmd re-executes the test binary as role. It runs no tests even if
// the role is lost on the way (the #11 bench once re-ran itself that way and
// left 249 processes behind).
func helperCmd(role string, env ...string) *exec.Cmd {
	cmd := exec.Command(os.Args[0], "-test.run=^$")
	cmd.Env = append(append(os.Environ(), "PTY_HELPER="+role), env...)
	return cmd
}
