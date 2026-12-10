package pty

import "testing"

// BenchmarkPtyStart is the time to create a PTY and start a program on it
// (Unix PTY or ConPTY). tests/pty_budget_test.go holds it under 50 ms.
func BenchmarkPtyStart(b *testing.B) {
	for b.Loop() {
		p, err := startPty(helperCmd("contract"), 0, 0)
		if err != nil {
			b.Fatal(err)
		}
		b.StopTimer()
		_ = p.Kill()
		_ = p.Wait()
		_ = p.Close()
		b.StartTimer()
	}
}
