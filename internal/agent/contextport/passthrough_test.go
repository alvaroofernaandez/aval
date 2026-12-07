package contextport

import "testing"

func TestPassthroughContract(t *testing.T) {
	RunFilterContract(t, func(t *testing.T) (OutputFilter, Runner) {
		run := ExecRunner()
		return Passthrough{Run: run}, run
	})
}
