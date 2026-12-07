//go:build windows

package facts

import (
	"os"
	"strings"
	"testing"
)

func TestParentOf_ReadsThisProcessOnWindows(t *testing.T) {
	ppid, name, ok := parentOf(os.Getpid())
	if !ok || ppid != os.Getppid() {
		t.Fatalf("parentOf(self) = %d, %q, %v; want parent %d", ppid, name, ok, os.Getppid())
	}
	if !strings.HasSuffix(strings.ToLower(name), ".exe") {
		t.Errorf("name %q, want an executable name", name)
	}
}

func TestParentOf_UnknownPidIsNotOK(t *testing.T) {
	if _, _, ok := parentOf(0x7ffffff0); ok {
		t.Error("an unknown pid was found")
	}
}
