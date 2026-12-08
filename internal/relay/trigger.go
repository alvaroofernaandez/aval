package relay

// The trigger of a relay, as metrics.jsonl records it (issue #71). The names
// are a documented, stable contract (docs/guide.md): the relay simulator
// reads them. cold-cache is part of the contract but stays reserved: nothing
// aval holds proves the cache was cold (odd/tasks/relay.md, follow-up of #393).
const (
	TriggerBoundaryCommit = "boundary-commit"
	TriggerBoundaryPlan   = "boundary-plan"
	TriggerAutoCompact    = "auto-compact"
	TriggerManualClear    = "manual-clear"
)

// MetricTrigger names the cause of a compaction the runtime reports as "auto"
// or "manual"; any other trigger is kept as it came.
func MetricTrigger(raw string) string {
	switch raw {
	case "auto":
		return TriggerAutoCompact
	case "manual":
		return TriggerManualClear
	}
	return raw
}

// BoundaryTrigger names the cause of a boundary clear from its signal.
func BoundaryTrigger(signal string) string {
	if signal == SignalPlanTask {
		return TriggerBoundaryPlan
	}
	return TriggerBoundaryCommit
}
