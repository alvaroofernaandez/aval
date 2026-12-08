package relay

import (
	"crypto/sha256"
	"encoding/hex"
	"path/filepath"
)

// Host is the app that runs the agent when it is not a bare terminal.
type Host struct {
	Name     string // "conductor", or "" for none
	Worktree string // the worktree the agent works in
}

// HostConductor names the Conductor app.
const HostConductor = "conductor"

// DetectHost reads the host from the environment. The variable names are
// UNVERIFIED against a live Conductor; a host that sets neither is not
// detected, never guessed.
func DetectHost(getenv func(string) string) Host {
	if wt := getenv("CONDUCTOR_WORKSPACE_PATH"); wt != "" {
		return Host{Name: HostConductor, Worktree: filepath.Clean(wt)}
	}
	return Host{}
}

// ChainKey is the key the relay chain of session is stored under. In a
// worktree host it names the worktree, so the epochs of one workspace share
// their brakes; elsewhere it is the session.
func (h Host) ChainKey(session string) string {
	if h.Worktree == "" {
		return session
	}
	sum := sha256.Sum256([]byte(h.Worktree))
	return "wt-" + hex.EncodeToString(sum[:8])
}
