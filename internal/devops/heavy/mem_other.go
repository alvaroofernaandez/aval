//go:build !darwin

package heavy

import "errors"

// ErrMacOnly is returned where the macOS memory counters do not exist.
var ErrMacOnly = errors.New("the memory watchdog reads macOS counters and runs only there")

// FreePercent needs macOS.
func FreePercent() (int, error) { return 0, ErrMacOnly }

// Memory needs macOS.
func Memory() (uint64, error) { return 0, ErrMacOnly }
