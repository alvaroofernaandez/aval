// Package api is the protocol of aval core and its server: JSON lines over a
// unix socket, one request, response or event per line (docs/core-protocol.md).
// The types build on every OS; the server is unix only.
package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"time"
)

// Version is the protocol version this build speaks. A client says it in its
// hello and a server with another one refuses it with ErrVersion.
const Version = 1

// MaxLine bounds one line of the protocol, in bytes.
const MaxLine = 1 << 20

// Request is a line a client sends. ID is chosen by the client and repeated in
// the response.
type Request struct {
	ID     uint64          `json:"id"`
	Method string          `json:"method"`
	Params json.RawMessage `json:"params,omitempty"`
}

// Response answers the request with the same ID: a Result or an Error.
type Response struct {
	ID     uint64          `json:"id"`
	Result json.RawMessage `json:"result,omitempty"`
	Error  *Error          `json:"error,omitempty"`
}

// Error is a failed request. Code is stable; Message is for people. It matches
// the sentinel with the same code, so errors.Is(err, ErrVersion) works on both
// sides of the socket.
type Error struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

func (e *Error) Error() string { return fmt.Sprintf("aval core: %s: %s", e.Code, e.Message) }

func (e *Error) Is(target error) bool {
	t, ok := target.(*Error)
	return ok && t.Code == e.Code
}

// The error codes a server answers with.
var (
	ErrVersion    = &Error{Code: "version", Message: "protocol version mismatch"}
	ErrHandshake  = &Error{Code: "handshake", Message: "the first request must be hello"}
	ErrPeer       = &Error{Code: "peer", Message: "the connection is from another user"}
	ErrBadRequest = &Error{Code: "bad_request", Message: "malformed request"}
	ErrNotFound   = &Error{Code: "not_found", Message: "no such terminal"}
	ErrInternal   = &Error{Code: "internal", Message: "internal error"}
)

// errorf is code's sentinel with a specific message.
func errorf(code *Error, format string, args ...any) *Error {
	return &Error{Code: code.Code, Message: fmt.Sprintf(format, args...)}
}

// Hello is the params and the result of the hello method.
type Hello struct {
	Version int       `json:"version"`
	Build   string    `json:"build,omitempty"`   // result only: the core's build, "dev" for a source build
	Methods []string  `json:"methods,omitempty"` // result only: every method the core serves, sorted
	Events  []string  `json:"events,omitempty"`  // result only: every event the core pushes
	Started time.Time `json:"started,omitzero"`  // result only: when the core started
}

// TerminalInfo is one terminal in the ls result.
type TerminalInfo struct {
	ID        string   `json:"id"`
	Command   []string `json:"command"`
	Cwd       string   `json:"cwd"`
	State     string   `json:"state"`
	ExitCode  int      `json:"exit_code"`
	Parent    string   `json:"parent,omitempty"`
	Workspace string   `json:"workspace,omitempty"`
}

// The sources of a provider's weekly share in ProviderUsage.LimitSource.
const (
	LimitStatusLine  = "status_line"  // the rate limits the status line persisted
	LimitSessionFile = "session_file" // the rate limits in the provider's local session files
	LimitNone        = "none"         // the provider exposes nothing: the share is n/a
)

// ProviderUsage is one provider in the usage result: what it spent and used
// in the 7-day window and the share of its weekly limit. A null SpendUSD or
// SharePercent is n/a; a limit is never estimated.
type ProviderUsage struct {
	Provider     string   `json:"provider"`
	SpendUSD     *float64 `json:"spend_usd"`
	Tokens       int64    `json:"tokens"`
	Window       string   `json:"window"`
	SharePercent *float64 `json:"share_percent"`
	LimitSource  string   `json:"limit_source"`
}

// WindowUsage is one provider in the usage.window result: its open 5-hour
// block. Start, End and RemainingS exist only while a block is open; a null
// SpendUSD or SharePercent is n/a, and a limit is never estimated.
type WindowUsage struct {
	Provider     string   `json:"provider"`
	Active       bool     `json:"active"`
	Start        string   `json:"start,omitempty"`
	End          string   `json:"end,omitempty"`
	RemainingS   *int64   `json:"remaining_s,omitempty"`
	SpendUSD     *float64 `json:"spend_usd"`
	Tokens       int64    `json:"tokens"`
	SharePercent *float64 `json:"share_percent"`
	LimitSource  string   `json:"limit_source"`
}

// WeekUsage is the usage.week result: the last 7 calendar days, today
// included, in the core's time zone. A null SpendUSD or Percent is n/a, and a
// limit is never estimated.
type WeekUsage struct {
	Billing string       `json:"billing"` // the usage.billing setting: subscription or api
	Days    []DayUsage   `json:"days"`    // oldest first: 7, or none without a source
	Agents  []AgentUsage `json:"agents"`  // by tokens, most first
	Limits  []WeekLimit  `json:"limits"`  // one per provider in use, by name
}

// DayUsage is one calendar day of WeekUsage.
type DayUsage struct {
	Date     string   `json:"date"` // YYYY-MM-DD
	Tokens   int64    `json:"tokens"`
	SpendUSD *float64 `json:"spend_usd"`
}

// AgentUsage is one agent and model of WeekUsage.
type AgentUsage struct {
	Agent    string   `json:"agent"`
	Model    string   `json:"model"`
	Tokens   int64    `json:"tokens"`
	SpendUSD *float64 `json:"spend_usd"`
}

// WeekLimit is a provider's weekly limit: Available is false and Percent nil
// when the provider exposes none.
type WeekLimit struct {
	Provider  string   `json:"provider"`
	Percent   *float64 `json:"percent"`
	Source    string   `json:"source"` // LimitStatusLine, LimitSessionFile or LimitNone
	Available bool     `json:"available"`
}

// ErrRunning is another server holding the state dir.
var ErrRunning = errors.New("aval core: already running")

// RunningError is a second server on a state dir whose lock another one
// holds. It matches ErrRunning.
type RunningError struct{ Dir string }

func (e *RunningError) Error() string {
	return fmt.Sprintf("aval core: already running on %s", e.Dir)
}

func (e *RunningError) Is(target error) bool { return target == ErrRunning }

// SocketPath is where the server listens: $XDG_RUNTIME_DIR/aval/core.sock when
// that variable is absolute, else core.sock in stateDir.
func SocketPath(env func(string) string, stateDir string) string {
	if run := env("XDG_RUNTIME_DIR"); filepath.IsAbs(run) {
		return filepath.Join(run, "aval", "core.sock")
	}
	return filepath.Join(stateDir, "core.sock")
}
