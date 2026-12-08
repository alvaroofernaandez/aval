//go:build windows

package pty

import (
	"errors"
	"os/exec"
)

// startPty is replaced by the ConPTY backend.
func startPty(cmd *exec.Cmd) (Pty, error) { return nil, errors.ErrUnsupported }
