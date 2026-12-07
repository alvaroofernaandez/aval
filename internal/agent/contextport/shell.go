package contextport

import (
	"context"
	"errors"
	"os"
	"os/exec"
)

// ExecRunner is the real Runner. env entries (KEY=value) are added to the
// process environment; tests use it to give a tool a throwaway HOME.
func ExecRunner(env ...string) Runner {
	return func(ctx context.Context, dir, name string, args ...string) ([]byte, int, error) {
		c := exec.CommandContext(ctx, name, args...)
		c.Dir = dir
		c.Env = append(os.Environ(), env...)
		out, err := c.Output()
		var ee *exec.ExitError
		if errors.As(err, &ee) {
			return out, ee.ExitCode(), nil
		}
		return out, 0, err
	}
}
