package main

import (
	"os"
	"testing"

	"github.com/alvaroofernaandez/aval/internal/lint"
)

// The slash commands the repo ships pass `aval lint`.
func TestShippedSlashCommandsPassLint(t *testing.T) {
	rep := lint.Run(os.DirFS("../../config/claude/commands"), lint.Rules(), lint.Options{})
	if rep.Errors() != 0 {
		t.Errorf("aval lint reports %d error(s): %+v", rep.Errors(), rep.Findings)
	}
}
