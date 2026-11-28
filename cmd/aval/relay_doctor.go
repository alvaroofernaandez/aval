package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/alvaroofernaandez/aval/internal/i18n"
	"github.com/alvaroofernaandez/aval/internal/relay"
	"github.com/alvaroofernaandez/aval/internal/relay/adapter/claudemod"
)

// relayDoctorReport is what `aval relay doctor` reports; the JSON keys are the
// machine contract and stay English.
type relayDoctorReport struct {
	Tier     string          `json:"tier"`
	Findings []relay.Finding `json:"findings"`
	tier     relay.Tier
	mod      string
}

// readRelayDoctor reads the live settings and the mod directory, nothing else:
// no process, no network.
func readRelayDoctor(c cmdIO) (relayDoctorReport, error) {
	tier := relay.TierOf(claudemod.Capabilities, relay.ModeNativeUI)
	rep := relayDoctorReport{Tier: tier.String(), tier: tier, Findings: []relay.Finding{}}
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
	if w, ok := env[envWindow].(string); ok {
		facts.Window, _ = strconv.Atoi(w)
	}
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
	relay.FindModNotLoaded:    i18n.Key("cli.relay.doctor.mod"),
	relay.FindWindowMismatch:  i18n.Key("cli.relay.doctor.window"),
	relay.FindSlowSessionHook: i18n.Key("cli.relay.doctor.slow"),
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
	if err := writeRows(c.stdout, rows); err != nil {
		return fmt.Errorf("relay doctor: %w", err)
	}
	return nil
}
