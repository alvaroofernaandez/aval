package relay

import "testing"

func TestMetricTrigger_NamesTheCauseOfARelay(t *testing.T) {
	for in, want := range map[string]string{
		"auto":   TriggerAutoCompact,
		"manual": TriggerManualClear,
		"relay":  "relay", // the mod's own: kept as it is
		"":       "",
	} {
		if got := MetricTrigger(in); got != want {
			t.Errorf("MetricTrigger(%q) = %q, want %q", in, got, want)
		}
	}
	for signal, want := range map[string]string{
		SignalCommit:   TriggerBoundaryCommit,
		SignalPlanTask: TriggerBoundaryPlan,
	} {
		if got := BoundaryTrigger(signal); got != want {
			t.Errorf("BoundaryTrigger(%q) = %q, want %q", signal, got, want)
		}
	}
	if TriggerBoundaryCommit != "boundary-commit" || TriggerBoundaryPlan != "boundary-plan" ||
		TriggerAutoCompact != "auto-compact" || TriggerManualClear != "manual-clear" {
		t.Error("the trigger names are a documented contract of metrics.jsonl")
	}
}
