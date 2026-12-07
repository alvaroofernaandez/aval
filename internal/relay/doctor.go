package relay

// Finding codes the doctor reports.
const (
	FindModNotLoaded    = "mod-not-loaded"
	FindWindowMismatch  = "window-mismatch"
	FindSlowSessionHook = "slow-session-start"
	// FindEarlyTriggerConflict: the user set the runtime's own compaction
	// limit, so aval left it and the relay cannot compact early there.
	FindEarlyTriggerConflict = "early-trigger-conflict"
)

// SlowHookSeconds is the declared timeout above which a third-party
// SessionStart hook is flagged: it runs after every relay (spike S5).
const SlowHookSeconds = 5

// Finding is one problem the doctor found and what fixes it.
type Finding struct {
	Code   string `json:"code"`
	Detail string `json:"detail"` // what is wrong, ASCII facts only
}

// Facts is what the doctor reads; every field comes from local state.
type Facts struct {
	Enabled      bool
	ModListed    bool     // the mod directory is in CLAUDE_CODE_PLUGIN_DIRS
	ModInstalled bool     // the mod directory exists
	Window       int      // CLAUDE_CODE_AUTO_COMPACT_WINDOW, 0 unset
	WantWindow   int      // hard tokens plus the engine's buffer
	SlowHooks    []string // SessionStart commands declared slower than SlowHookSeconds
}

// Diagnose returns the findings for f; a relay that is off has none.
func Diagnose(f Facts) []Finding {
	if !f.Enabled {
		return nil
	}
	var out []Finding
	if !f.ModListed || !f.ModInstalled {
		out = append(out, Finding{Code: FindModNotLoaded})
	}
	if f.Window != f.WantWindow {
		out = append(out, Finding{Code: FindWindowMismatch})
	}
	for _, h := range f.SlowHooks {
		out = append(out, Finding{Code: FindSlowSessionHook, Detail: h})
	}
	return out
}
