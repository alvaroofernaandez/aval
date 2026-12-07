package claude

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/alvaroofernaandez/aval/internal/core/agentcfg"
)

// CLI runs `claude <args>` and returns its output; a non-zero exit is an error.
type CLI func(args ...string) ([]byte, error)

// MCPOutcome is what registering one server did, or would do on a dry run.
type MCPOutcome struct {
	Name   string
	Action string // MCPRegister, MCPKeep or MCPConflict
}

// The actions of RegisterMCP.
const (
	MCPRegister = "register" // added (or would be added) to the user scope
	MCPKeep     = "keep"     // already registered with aval's definition
	MCPConflict = "conflict" // a server of that name exists with another definition: left alone
)

// cliTimeout bounds one `claude mcp` call: get health-checks the server.
const cliTimeout = 30 * time.Second

// FindCLI is the claude executable in the PATH value path, "" when there is none.
func FindCLI(path string) string {
	for _, dir := range filepath.SplitList(path) {
		for _, name := range []string{"claude", "claude.exe", "claude.cmd"} {
			p := filepath.Join(dir, name)
			if fi, err := os.Stat(p); err == nil && !fi.IsDir() && (runtime.GOOS == "windows" || fi.Mode()&0o111 != 0) {
				return p
			}
		}
	}
	return ""
}

// ExecCLI is the CLI that runs the claude executable at bin.
func ExecCLI(bin string) CLI {
	return func(args ...string) ([]byte, error) {
		ctx, cancel := context.WithTimeout(context.Background(), cliTimeout)
		defer cancel()
		return exec.CommandContext(ctx, bin, args...).CombinedOutput()
	}
}

// RegisterMCP registers servers with Claude Code through `claude mcp`, which
// owns ~/.claude.json: aval never writes that file. A server that is denied or
// already registered is not touched, and a name taken by a server aval did
// not create is reported as a conflict, never overwritten. With dry, cli is
// not called.
func RegisterMCP(cli CLI, servers []agentcfg.MCPServer, denied []string, dry bool) ([]MCPOutcome, error) {
	var out []MCPOutcome
	for _, s := range servers {
		if slices.Contains(denied, s.Name) {
			continue
		}
		o := MCPOutcome{Name: s.Name, Action: MCPRegister}
		if dry {
			out = append(out, o)
			continue
		}
		if got, err := cli("mcp", "get", s.Name); err == nil {
			o.Action = MCPConflict
			if managed(string(got), s) {
				o.Action = MCPKeep
			}
			out = append(out, o)
			continue
		}
		def, err := json.Marshal(struct {
			Type    string   `json:"type"`
			Command string   `json:"command"`
			Args    []string `json:"args,omitempty"`
		}{"stdio", s.Command, s.Args})
		if err != nil {
			return out, err
		}
		if b, err := cli("mcp", "add-json", s.Name, string(def), "--scope", "user"); err != nil {
			return out, fmt.Errorf("claude mcp add-json %s: %w: %s", s.Name, err, strings.TrimSpace(string(b)))
		}
		out = append(out, o)
	}
	return out, nil
}

// managed says whether a `claude mcp get` answer describes aval's definition of s.
func managed(got string, s agentcfg.MCPServer) bool {
	return strings.Contains(got, s.Command) && strings.Contains(got, strings.Join(s.Args, " "))
}
