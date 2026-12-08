package relay

import "testing"

func TestEstimator_RatiosRoundTrip(t *testing.T) {
	var e Estimator
	e.Calibrate("opus", 100_000, 130_000)
	got := e.Ratios()
	if len(got) != 1 || got["opus"] != 1.3 {
		t.Fatalf("Ratios() = %v, want opus 1.3", got)
	}
	got["opus"] = 9 // a copy: the estimator is not touched
	if e.Ratios()["opus"] != 1.3 {
		t.Error("Ratios() must return a copy")
	}
	restored := NewEstimator(e.Ratios())
	if a, b := e.Transcript("opus", 0, 175_000, 1_000_000), restored.Transcript("opus", 0, 175_000, 1_000_000); a != b {
		t.Errorf("restored estimator reads %+v, want %+v", b, a)
	}
}

func TestDoctor_FlagsCalibrationDrift(t *testing.T) {
	f := sound()
	f.Ratios = map[string]float64{"opus": 1.40, "gpt-5": 1.05, "haiku": 0.60}
	got := Diagnose(f)
	if c := codes(got); len(c) != 2 || c[0] != FindCalibrationDrift || c[1] != FindCalibrationDrift {
		t.Fatalf("findings %v, want two %s (opus, haiku; sorted by model)", c, FindCalibrationDrift)
	}
	if got[0].Detail != "haiku x0.60" || got[1].Detail != "opus x1.40" {
		t.Errorf("details %q, %q", got[0].Detail, got[1].Detail)
	}
	f.Ratios = map[string]float64{"opus": 1 + transcriptErrPct}
	if c := codes(Diagnose(f)); len(c) != 0 {
		t.Errorf("a ratio inside the assumed bound: findings %v, want none", c)
	}
}
