// Package runtime holds the profiles of the runtimes whose plugin API can
// answer compaction in place (#68): Pi, OpenCode, Kilo Code, Hermes and
// OpenClaw. A profile carries the vector the documentation promises and the
// result of the spike that must prove it; the vector in force follows the
// spike, never the documentation.
package runtime

import (
	"strings"

	"github.com/alvaroofernaandez/aval/internal/relay"
)

// Spike is the result of the spike that proves a runtime's documented vector.
type Spike int

const (
	SpikeNotRun Spike = iota
	SpikePassed
	SpikeFailed
)

// FindSlotConflict is the doctor finding for a taken engine or provider slot.
const FindSlotConflict = "slot-conflict"

// Profile is one runtime and its plugin generation.
type Profile struct {
	Name       string
	Generation int // plugin generation, 0 when the runtime has one
	Documented relay.Capabilities
	Floor      relay.Capabilities // what the floor of #67 gives with no shim
	Spike      Spike
	Shim       bool   // the runtime's shim ships with aval
	Slot       string // the single-occupant slot the shim would take, if any
}

// Caps is the vector in force. With no shim the runtime has only the floor of
// #67. With one, the documented vector counts only after its spike passed;
// otherwise it is one tier lower: a replace that was never seen working is
// steering.
func (p Profile) Caps() relay.Capabilities {
	switch {
	case !p.Shim:
		return p.Floor
	case p.Spike == SpikePassed:
		return p.Documented
	}
	return relay.Degrade(p.Documented, relay.ProbeReplace)
}

var (
	floorMCP      = relay.Capabilities{MCP: true}
	floorMCPRules = relay.Capabilities{MCP: true, Rules: true}
)

// withMCP adds the floor's MCP and rules flags to a compaction vector.
func withMCP(c relay.Capabilities, floor relay.Capabilities) relay.Capabilities {
	c.MCP, c.Rules = floor.MCP, floor.Rules
	return c
}

var (
	replace = relay.Capabilities{Compaction: relay.CompactionReplace, Inject: true}
	steer   = relay.Capabilities{Compaction: relay.CompactionSteer, Inject: true}
)

// profiles are the documented vectors. Every Spike is NotRun and no shim ships
// until its spike (P1, P2, O1 or H1 of #68) has passed.
var profiles = []Profile{
	{Name: "pi", Documented: relay.Capabilities{Compaction: relay.CompactionReplace, Inject: true, Session: relay.SessionRestart}},
	{Name: "opencode", Generation: 2, Documented: withMCP(replace, floorMCPRules), Floor: floorMCPRules},
	{Name: "opencode", Generation: 1, Documented: withMCP(steer, floorMCPRules), Floor: floorMCPRules},
	{Name: "kilo", Documented: withMCP(steer, floorMCP), Floor: floorMCP},
	{Name: "hermes", Documented: withMCP(replace, floorMCP), Floor: floorMCP, Slot: "context engine"},
	{Name: "openclaw", Documented: relay.Capabilities{Compaction: relay.CompactionReplace, MCP: true}, Floor: floorMCP, Slot: "compaction provider"},
}

var aliases = map[string]string{
	"pi": "pi", "pi-coding-agent": "pi", "opencode": "opencode", "kilo": "kilo", "kilo-code": "kilo",
	"kilocode": "kilo", "hermes": "hermes", "hermes-agent": "hermes", "openclaw": "openclaw",
}

// Lookup returns the profile of the client that named itself client (its MCP
// clientInfo name). generation picks an OpenCode plugin generation; 0 means the
// newest. Kilo has one profile until it is on a v2 base.
func Lookup(client string, generation int) (Profile, bool) {
	name, ok := aliases[strings.ToLower(client)]
	if !ok {
		return Profile{}, false
	}
	if name == "opencode" && generation == 0 {
		generation = 2
	}
	for _, p := range profiles {
		if p.Name == name && (p.Generation == 0 || p.Generation == generation) {
			return p, true
		}
	}
	return Profile{}, false
}

// Conflict reports an occupant of p's slot that aval would displace. Taking a
// slot someone else holds needs the user's configuration (A12).
func Conflict(p Profile, occupant string, configured bool) (relay.Finding, bool) {
	if p.Slot == "" || occupant == "" || occupant == "aval" || configured {
		return relay.Finding{}, false
	}
	return relay.Finding{Code: FindSlotConflict, Detail: occupant}, true
}
