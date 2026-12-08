package relay

import (
	"fmt"
	"maps"
	"math"
	"slices"
)

// Finding codes the doctor reports.
const (
	FindModNotLoaded     = "mod-not-loaded"
	FindWindowMismatch   = "window-mismatch"
	FindSlowSessionHook  = "slow-session-start"
	FindCalibrationDrift = "calibration-drift"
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
	ModListed    bool               // the mod directory is in CLAUDE_CODE_PLUGIN_DIRS
	ModInstalled bool               // the mod directory exists
	Window       int                // CLAUDE_CODE_AUTO_COMPACT_WINDOW, 0 unset
	WantWindow   int                // hard tokens plus the engine's buffer
	SlowHooks    []string           // SessionStart commands declared slower than SlowHookSeconds
	Ratios       map[string]float64 // learned estimator ratio per model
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
	return append(out, drift(f.Ratios)...)
}

// drift flags a model whose learned ratio left the error bound the estimate
// assumes: the transcript reading is then off by more than the relay allows.
func drift(ratios map[string]float64) []Finding {
	var out []Finding
	for _, m := range slices.Sorted(maps.Keys(ratios)) {
		if r := ratios[m]; math.Abs(r-1) > transcriptErrPct {
			out = append(out, Finding{Code: FindCalibrationDrift, Detail: fmt.Sprintf("%s x%.2f", m, r)})
		}
	}
	return out
}
