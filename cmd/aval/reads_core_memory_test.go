//go:build unix || windows

package main

import "testing"

func TestCoreMemoryOptionWiresOnlyAStoreItCanOpen(t *testing.T) {
	for _, tc := range []struct{ env, want string }{{"", "sqlite"}, {"sqlite", "sqlite"}, {"engram", "engram"}, {"foo", ""}} {
		mem, store := coreMemoryOption(cmdIO{env: envMap(map[string]string{"AVAL_MEMORY_STORE": tc.env})})
		if store != tc.want || (mem != nil) != (tc.want != "") {
			t.Errorf("AVAL_MEMORY_STORE=%q: store %q, wired %v; want %q", tc.env, store, mem != nil, tc.want)
		}
	}
}
