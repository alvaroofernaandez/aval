package main

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/alvaroofernaandez/aval/internal/i18n"
	"github.com/alvaroofernaandez/aval/internal/relay"
	"github.com/alvaroofernaandez/aval/internal/relay/adapter/claudemod"
	"github.com/alvaroofernaandez/aval/internal/relay/runtime/hookdialect"
)

// relayDoctorReport is what `aval relay doctor` reports; the JSON keys are the
// machine contract and stay English.
type relayDoctorReport struct {
	Tier     string          `json:"tier"`
	Findings []relay.Finding `json:"findings"`
	// Limits are what the relay cannot do on a runtime; information, not a
	// problem, so they never change the exit code.
	Limits []relayLimit `json:"limits"`
	// Host is set when the agent runs inside an app such as Conductor.
	Host *relayHostReport `json:"host,omitempty"`
	tier relay.Tier
	mod  string
}

// relayHostReport is what doctor knows of the app hosting the agent. A check
// aval cannot verify from outside the host says "unknown", never "ok".
type relayHostReport struct {
	Name     string            `json:"name"`
	Worktree string            `json:"worktree"`
	Checks   map[string]string `json:"checks"`
}

const (
	checkOK      = "ok"
	checkMissing = "missing"
	checkUnknown = "unknown"
)

// hostReport checks what a host leaves aval able to check: the worktree. That
// the hosted agent loads user-level plugins, hooks and MCP servers is the
// host's own behaviour, so those checks are unknown.
func hostReport(h relay.Host) *relayHostReport {
	if h.Name == "" {
		return nil
	}
	wt := checkOK
	if st, err := os.Stat(h.Worktree); err != nil || !st.IsDir() {
		wt = checkMissing
	}
	return &relayHostReport{Name: h.Name, Worktree: h.Worktree, Checks: map[string]string{
		"worktree": wt, "user-plugins": checkUnknown, "hooks": checkUnknown, "mcp": checkUnknown,
	}}
}

// relayLimit is one honest limit of a runtime.
type relayLimit struct {
	Code    string `json:"code"`
	Runtime string `json:"runtime"`
}

// limitNoEarlyTrigger: aval cannot compact before the runtime's own threshold.
const limitNoEarlyTrigger = "no-early-trigger"

// limitUserEarlyTrigger: the user set the runtime's own compaction limit, so
// aval did not write its own and the relay compacts where the user said.
const limitUserEarlyTrigger = "early-trigger-user"

var limitKeys = map[string]string{
	limitNoEarlyTrigger:   i18n.Key("cli.relay.doctor.limit"),
	limitUserEarlyTrigger: i18n.Key("cli.relay.doctor.limit.user"),
}

// dialectDoctor reads the runtimes whose relay hooks are installed under home.
// A runtime with no early trigger is a limit; so is one whose early-trigger
// key is the user's, not aval's: aval left it as it is. Both are information.
func dialectDoctor(home string) []relayLimit {
	limits := []relayLimit{}
	names := make([]string, 0, len(hookdialect.All))
	for n := range hookdialect.All {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, n := range names {
		d := hookdialect.All[n]
		if d.Config.Layout == hookdialect.LayoutNone {
			continue
		}
		dir := filepath.Join(home, filepath.FromSlash(d.Config.Dir))
		raw, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(d.Config.File)))
		if err != nil || !d.Installed(raw) {
			continue
		}
		if !d.EarlyTrigger {
			limits = append(limits, relayLimit{Code: limitNoEarlyTrigger, Runtime: n})
			continue
		}
		cfg, _ := os.ReadFile(filepath.Join(dir, filepath.FromSlash(d.Config.Limit)))
		if d.LimitOf(cfg) == hookdialect.LimitUser {
			limits = append(limits, relayLimit{Code: limitUserEarlyTrigger, Runtime: n})
		}
	}
	return limits
}

// readRelayDoctor reads the live settings and the mod directory, nothing else:
// no process, no network.
func readRelayDoctor(c cmdIO) (relayDoctorReport, error) {
	tier := relay.TierOf(claudemod.Capabilities, relay.ModeNativeUI)
	rep := relayDoctorReport{Tier: tier.String(), tier: tier, Findings: []relay.Finding{}, Limits: []relayLimit{}}
	rep.Host = hostReport(relay.DetectHost(c.env))
	home, err := userHomeDir(c.env)
	if err != nil || home == "" {
		return rep, nil
	}
	mod := filepath.Join(home, ".claude", "aval-relay")
	rep.mod = mod
	settings, _, err := readSettings(filepath.Join(home, ".claude", "settings.json"))
	if err != nil {
		return relayDoctorReport{}, err
	}
	env, _ := settings["env"].(map[string]any)
	facts := relay.Facts{
		Enabled:    env[envRelay] == "1",
		ModListed:  containsDir(splitDirs(env[envPluginDirs]), mod),
		WantWindow: relayPolicy(c.env).HardTokens + compactionBuffer,
		SlowHooks:  slowSessionStartHooks(settings),
	}
	if _, err := os.Stat(mod); err == nil {
		facts.ModInstalled = true
	}
	if store, ok := relayStore(c.env); ok {
		facts.Ratios, _ = store.ReadCalibration()
	}
	if w, ok := env[envWindow].(string); ok {
		facts.Window, _ = strconv.Atoi(w)
	}
	rep.Limits = dialectDoctor(home)
	if found := relay.Diagnose(facts); found != nil {
		rep.Findings = found
	}
	return rep, nil
}

func containsDir(dirs []string, want string) bool {
	for _, d := range dirs {
		if filepath.Clean(d) == filepath.Clean(want) {
			return true
		}
	}
	return false
}

// slowSessionStartHooks lists the commands of third-party SessionStart hooks
// whose declared timeout is over relay.SlowHookSeconds. aval's own hooks are
// skipped.
func slowSessionStartHooks(settings map[string]any) []string {
	var out []string
	hooks, _ := settings["hooks"].(map[string]any)
	groups, _ := hooks["SessionStart"].([]any)
	for _, g := range groups {
		group, _ := g.(map[string]any)
		list, _ := group["hooks"].([]any)
		for _, h := range list {
			hook, _ := h.(map[string]any)
			cmd, _ := hook["command"].(string)
			timeout, _ := hook["timeout"].(float64)
			if cmd != "" && timeout > relay.SlowHookSeconds && !strings.HasPrefix(cmd, "aval ") && !strings.Contains(cmd, "/aval ") {
				out = append(out, cmd)
			}
		}
	}
	return out
}

// relayDoctorCmd runs `aval relay doctor [--json]`. It exits 1 when it found a
// problem, so a script can gate on it.
func relayDoctorCmd(asJSON bool, flags uiFlags, c cmdIO) error {
	rep, err := readRelayDoctor(c)
	if err != nil {
		return err
	}
	if asJSON {
		if err := writeJSON(c.stdout, rep); err != nil {
			return err
		}
	} else if err := printRelayDoctor(rep, flags, c); err != nil {
		return err
	}
	if len(rep.Findings) > 0 {
		return exitCode(1)
	}
	return nil
}

var doctorKeys = map[string]string{
	relay.FindModNotLoaded:     i18n.Key("cli.relay.doctor.mod"),
	relay.FindWindowMismatch:   i18n.Key("cli.relay.doctor.window"),
	relay.FindSlowSessionHook:  i18n.Key("cli.relay.doctor.slow"),
	relay.FindCalibrationDrift: i18n.Key("cli.relay.doctor.drift"),
}

func printRelayDoctor(rep relayDoctorReport, flags uiFlags, c cmdIO) error {
	ui, err := langOnlySettings(flags, c.env)
	if err != nil {
		return err
	}
	tr := i18n.New(ui.Lang)
	rows := [][2]string{{tr.T("cli.relay.status.label.tier", nil), tr.T(tierKeys[rep.tier], i18n.Args{"tier": rep.Tier})}}
	if len(rep.Findings) == 0 {
		rows = append(rows, [2]string{tr.T("cli.relay.doctor.label", nil), tr.T("cli.relay.doctor.ok", nil)})
	}
	for _, f := range rep.Findings {
		rows = append(rows, [2]string{tr.T("cli.relay.doctor.label", nil), tr.T(doctorKeys[f.Code], i18n.Args{"detail": f.Detail, "mod": rep.mod})})
	}
	if h := rep.Host; h != nil {
		rows = append(rows, [2]string{tr.T("cli.relay.doctor.host.label", nil), tr.T("cli.relay.doctor.host", i18n.Args{"name": h.Name, "worktree": h.Worktree, "state": h.Checks["worktree"]})})
	}
	for _, l := range rep.Limits {
		rows = append(rows, [2]string{tr.T("cli.relay.doctor.limit.label", nil), tr.T(limitKeys[l.Code], i18n.Args{"runtime": l.Runtime})})
	}
	if err := writeRows(c.stdout, rows); err != nil {
		return fmt.Errorf("relay doctor: %w", err)
	}
	return nil
}
