package main

import (
	"bytes"
	"io"
	"strings"
	"testing"

	"github.com/alvaroofernaandez/aval/internal/core/secrets"
)

// The budgets of #138: aval secrets get and aval secrets exec cost under
// 50 ms with the in-memory store (the real keychain adds its own latency,
// documented in docs/guides/secrets.md). tests/secrets_budget_test.go gates them.

func benchSecrets(b *testing.B, args ...string) {
	store := secrets.NewMemory()
	_ = store.Set("GH_TOKEN", "tok-bench")
	d := secretsDeps{store: store, exec: func(string, []string, []string) error { return nil }, tty: func(io.Writer) bool { return true }}
	for b.Loop() {
		var out, errb bytes.Buffer
		c := cmdIO{stdin: strings.NewReader(""), stdout: &out, stderr: &errb, env: func(string) string { return "" }}
		if err := runSecrets(args, c, d); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkSecretsGet(b *testing.B) { benchSecrets(b, "get", "GH_TOKEN", "--show") }

func BenchmarkSecretsExec(b *testing.B) {
	benchSecrets(b, "exec", "GITHUB_TOKEN=GH_TOKEN", "--", "go", "--token={{secret:GH_TOKEN}}")
}
