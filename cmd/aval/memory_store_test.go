package main

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// memoryEnv is an environment whose state lives in a temporary directory.
func memoryEnv(state string, extra map[string]string) func(string) string {
	return func(k string) string {
		if v, ok := extra[k]; ok {
			return v
		}
		return map[string]string{"XDG_STATE_HOME": state, "HOME": state}[k]
	}
}

// runMemoryHome runs `aval memory` with no injected store.
func runMemoryHome(state string, args ...string) (string, error) {
	var out bytes.Buffer
	err := runMemory(args, cmdIO{stdin: strings.NewReader(""), stdout: &out, stderr: &out, env: memoryEnv(state, nil)})
	return out.String(), err
}

func TestMemoryDefaultsToTheOwnStoreInAvalState(t *testing.T) {
	state := t.TempDir()
	if _, err := runMemoryHome(state, "save", "Own store", "lives in aval state", "--project", "p1"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(state, "aval", "memory", "memory.db")); err != nil {
		t.Fatalf("the default store is not in aval's state dir: %v", err)
	}
	out, err := runMemoryHome(state, "search", "state", "--project", "p1")
	if err != nil || !strings.Contains(out, "Own store") {
		t.Fatalf("search = %q, %v; want the saved observation, found by a second call", out, err)
	}
}

func TestMemoryStoreSelection(t *testing.T) {
	for name, tc := range map[string]struct {
		env  map[string]string
		flag string
		want string
	}{
		"default":        {nil, "", "*memory.SQLite"},
		"flag engram":    {nil, "engram", "*memory.Engram"},
		"env engram":     {map[string]string{"AVAL_MEMORY_STORE": "engram"}, "", "*memory.Engram"},
		"flag beats env": {map[string]string{"AVAL_MEMORY_STORE": "engram"}, "sqlite", "*memory.SQLite"},
	} {
		t.Run(name, func(t *testing.T) {
			s, closeStore, err := openMemory(cmdIO{env: memoryEnv(t.TempDir(), tc.env)}, tc.flag)
			if err != nil {
				t.Fatal(err)
			}
			defer closeStore()
			if got := fmt.Sprintf("%T", s); got != tc.want {
				t.Fatalf("store = %s, want %s", got, tc.want)
			}
		})
	}
	_, _, err := openMemory(cmdIO{env: memoryEnv(t.TempDir(), nil)}, "bogus")
	var u *usageError
	if !errors.As(err, &u) {
		t.Fatalf("unknown store error = %v, want a usage error", err)
	}
}
