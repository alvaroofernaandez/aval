//go:build integration

package secrets

import (
	"os"
	"runtime"
	"testing"
)

// storeMissing skips where no usable store exists; CI sets AVAL_REQUIRE_STORE so
// a store that failed to come up fails the job instead of passing as a skip.
func storeMissing(t *testing.T, err error) {
	t.Helper()
	if os.Getenv("AVAL_REQUIRE_STORE") != "" {
		t.Fatal("store required but not usable:", err)
	}
	t.Skip("keychain not usable here:", err)
}

func TestDefaultRoundTripAgainstTheRealKeychain(t *testing.T) {
	s := Default()
	const n = "aval-it-roundtrip"
	t.Cleanup(func() { _ = s.Delete(n) })
	if err := s.Set(n, `v"a\l`); err != nil {
		storeMissing(t, err)
	}
	if v, err := s.Get(n); err != nil || v != `v"a\l` {
		t.Fatalf("Get = %q, %v", v, err)
	}
	if names, _ := s.List(); len(names) == 0 {
		t.Error("List is empty after Set")
	}
	if err := s.Delete(n); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Get(n); err == nil {
		t.Error("still there after Delete")
	}
}

// `security -i` must fail when the command it runs fails, or macStore.Set
// would report success for a value that was never stored.
func TestSecurityInteractiveExitsWithTheFailedCommandStatus(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("macOS keychain only")
	}
	const n = "aval-it-exit"
	s := &macStore{run: execRunner}
	t.Cleanup(func() { _ = s.Delete(n) })
	if err := s.Set(n, "v"); err != nil {
		storeMissing(t, err)
	}
	// Without -U a second add is a duplicate: security exits 45.
	_, err := execRunner("security", []string{"-i"}, "add-generic-password -a "+service+" -s "+n+` -w "v"`+"\n")
	if code, ok := exitCodeOf(err); !ok || code != 45 {
		t.Fatalf("security -i duplicate add: err = %v, want exit status 45", err)
	}
}

// BenchmarkRealStoreGet is the latency of one Get against the OS store, the
// number docs/guides/secrets.md reports: go test -tags integration -run '^$'
// -bench RealStore ./internal/core/secrets
func BenchmarkRealStoreGet(b *testing.B) {
	s := Default()
	const n = "aval-it-bench"
	b.Cleanup(func() { _ = s.Delete(n) })
	if err := s.Set(n, "v"); err != nil {
		b.Skip("keychain not usable here:", err)
	}
	for b.Loop() {
		if _, err := s.Get(n); err != nil {
			b.Fatal(err)
		}
	}
}
