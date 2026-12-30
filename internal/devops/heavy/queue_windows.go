package heavy

import (
	"errors"
	"io"
)

var errUnix = errors.New("the heavy queue needs Unix file locks")

func killPID(int) bool { return false }

// Holder needs Unix.
func Holder(string) (string, bool) { return "", false }

// RunOptions configure Run.
type RunOptions struct {
	Argv           []string
	Env            []string
	Lock, Last     string
	Stdout, Stderr io.Writer
}

// Run needs Unix.
func Run(RunOptions) (int, error) { return 0, errUnix }
