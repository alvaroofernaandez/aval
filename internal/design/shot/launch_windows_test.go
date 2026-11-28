//go:build windows

package shot

// alive cannot tell on Windows without a new dependency, so the process check
// is skipped there (aliveSupported is false).
func alive(int) bool { return false }

const aliveSupported = false
