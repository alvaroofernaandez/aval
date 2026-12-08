package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/alvaroofernaandez/aval/internal/relay"
	"github.com/alvaroofernaandez/aval/internal/relay/adapter/statefs"
)

func TestRelayDoctor_ReportsCalibrationDrift(t *testing.T) {
	home := relayDoctorHome(t, "{}", true)
	if err := os.WriteFile(filepath.Join(home, ".claude", "settings.json"), []byte(relayHealthySettings(t, home)), 0o600); err != nil {
		t.Fatal(err)
	}
	store := statefs.Store{Dir: filepath.Join(home, "state", "aval", "relay")}
	if err := store.WriteCalibration(map[string]float64{"opus": 1.5}); err != nil {
		t.Fatal(err)
	}
	r, d := runRelayDoctor(t, home)
	if len(d.Findings) != 1 || d.Findings[0].Code != relay.FindCalibrationDrift || d.Findings[0].Detail != "opus x1.50" {
		t.Fatalf("findings %+v, want one %s for opus", d.Findings, relay.FindCalibrationDrift)
	}
	if r.code != 1 {
		t.Errorf("exit %d, want 1: a drift is a finding", r.code)
	}
}
