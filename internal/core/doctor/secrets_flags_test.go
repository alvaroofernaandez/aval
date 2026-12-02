package doctor

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/alvaroofernaandez/aval/internal/core/secrets"
)

func flagMachine(t *testing.T, server string) (Options, string) {
	t.Helper()
	opt := secMachine(t)
	mcp := filepath.Join(opt.Repo, ".mcp.json")
	w(t, mcp, `{"mcpServers":{`+server+`}}`)
	return opt, mcp
}

func argsOf(srv map[string]any) []string {
	var out []string
	for _, a := range srv["args"].([]any) {
		out = append(out, a.(string))
	}
	return out
}

func noBackup(string, []byte) error { return nil }

func TestMigrateSecretsMovesFlagValuesToTheStore(t *testing.T) {
	opt, mcp := flagMachine(t, `"srv":{"command":"npx","args":["-y","pkg","--token=`+secret+`","--api-key","k-2","--port=80"]}`)
	store := secrets.NewMemory()
	moved, err := MigrateSecrets(opt, store, noBackup)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(mcp)
	if strings.Contains(string(b), secret) || strings.Contains(string(b), "k-2") {
		t.Errorf("a value is still in the file:\n%s", b)
	}
	if v, err := store.Get("srv.token"); err != nil || v != secret {
		t.Errorf("srv.token = %q, %v", v, err)
	}
	if v, err := store.Get("srv.api-key"); err != nil || v != "k-2" {
		t.Errorf("srv.api-key = %q, %v", v, err)
	}
	srv := readServer(t, mcp, "srv")
	want := []string{"secrets", "exec", "--", "npx", "-y", "pkg", "--token={{secret:srv.token}}", "--api-key", "{{secret:srv.api-key}}", "--port=80"}
	if srv["command"] != "aval" || !slices.Equal(argsOf(srv), want) {
		t.Errorf("entry = %v %v, want aval %v", srv["command"], argsOf(srv), want)
	}
	if len(moved) != 2 {
		t.Errorf("moved = %v, want two entries", moved)
	}
}

func TestMigrateSecretsFlagsAndEnvShareOneWrapper(t *testing.T) {
	opt, mcp := flagMachine(t, `"srv":{"command":"x","args":["--token=`+secret+`"],"env":{"GH_TOKEN":"e-1"}}`)
	if _, err := MigrateSecrets(opt, secrets.NewMemory(), noBackup); err != nil {
		t.Fatal(err)
	}
	want := []string{"secrets", "exec", "GH_TOKEN=srv.GH_TOKEN", "--", "x", "--token={{secret:srv.token}}"}
	if got := argsOf(readServer(t, mcp, "srv")); !slices.Equal(got, want) {
		t.Errorf("args = %v, want %v", got, want)
	}
}

func TestMigrateSecretsFlagsInAnExistingWrapper(t *testing.T) {
	opt, mcp := flagMachine(t, `"srv":{"command":"aval","args":["secrets","exec","--","x","--token=`+secret+`"],"env":{"GH_TOKEN":"e-1"}}`)
	if _, err := MigrateSecrets(opt, secrets.NewMemory(), noBackup); err != nil {
		t.Fatal(err)
	}
	want := []string{"secrets", "exec", "GH_TOKEN=srv.GH_TOKEN", "--", "x", "--token={{secret:srv.token}}"}
	if got := argsOf(readServer(t, mcp, "srv")); !slices.Equal(got, want) {
		t.Errorf("args = %v, want %v", got, want)
	}
}

func TestMigrateSecretsFlagsAreIdempotent(t *testing.T) {
	opt, mcp := flagMachine(t, `"srv":{"command":"x","args":["--token=`+secret+`","--api-key","k-2"]}`)
	store := secrets.NewMemory()
	if _, err := MigrateSecrets(opt, store, noBackup); err != nil {
		t.Fatal(err)
	}
	first, _ := os.ReadFile(mcp)
	calls := 0
	moved, err := MigrateSecrets(opt, store, func(string, []byte) error { calls++; return nil })
	if err != nil {
		t.Fatal(err)
	}
	second, _ := os.ReadFile(mcp)
	if string(first) != string(second) || len(moved) != 0 || calls != 0 {
		t.Errorf("second run changed something: moved=%v backups=%d\n%s", moved, calls, second)
	}
}

func TestMigrateSecretsSnapshotCoversFlags(t *testing.T) {
	opt, _ := flagMachine(t, `"srv":{"command":"x","args":["--token=`+secret+`","--api-key","k-2"]}`)
	var snap []byte
	if _, err := MigrateSecrets(opt, secrets.NewMemory(), func(_ string, r []byte) error { snap = r; return nil }); err != nil {
		t.Fatal(err)
	}
	s := string(snap)
	if strings.Contains(s, secret) || strings.Contains(s, "k-2") || !strings.Contains(s, "--token=<keychain:srv.token>") || !strings.Contains(s, "<keychain:srv.api-key>") {
		t.Errorf("snapshot should keep the shape with placeholders:\n%s", s)
	}
}

func TestMigrateSecretsNeverLosesAValueToANameCollision(t *testing.T) {
	opt, mcp := flagMachine(t, `"s":{"command":"npx","args":["--token","AAA","--token","BBB"],"env":{"token":"CCC"}},"t":{"command":"y","env":{"api_key":"new-value"}}`)
	store := secrets.NewMemory()
	if err := store.Set("t.api_key", "preexisting"); err != nil {
		t.Fatal(err)
	}
	if _, err := MigrateSecrets(opt, store, noBackup); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(mcp)
	for _, v := range []string{"AAA", "BBB", "CCC", "new-value"} {
		if strings.Contains(string(b), v) {
			t.Errorf("%s is still in the file", v)
		}
	}
	names, _ := store.List()
	var held []string
	for _, n := range names {
		v, _ := store.Get(n)
		held = append(held, v)
	}
	for _, v := range []string{"AAA", "BBB", "CCC", "new-value", "preexisting"} {
		if !slices.Contains(held, v) {
			t.Errorf("value %q lost; store %v", v, held)
		}
	}
}

func TestBackupNeverHoldsAValueTheCheckReports(t *testing.T) {
	opt, mcp := flagMachine(t, `"a":{"command":"x","args":["FOO_TOKEN=bare-val","--api-key=flag-val"]},"b":{"type":"http","url":"https://h","headers":{"X Api Key":"hdr-val"},"headersHelper":"other-tool"}`)
	var snap []byte
	if _, err := MigrateSecrets(opt, secrets.NewMemory(), func(_ string, r []byte) error { snap = r; return nil }); err != nil {
		t.Fatal(err)
	}
	for _, v := range []string{"bare-val", "flag-val", "hdr-val"} {
		if strings.Contains(string(snap), v) {
			t.Errorf("the backup holds %q:\n%s", v, snap)
		}
	}
	if len(serverSecretKeys(readServer(t, mcp, "b"))) == 0 {
		t.Error("the header the check reports was expected to stay inline")
	}
}

func TestSecretFlagName(t *testing.T) {
	for name, want := range map[string]bool{
		"token": true, "api-key": true, "apikey": true, "API_KEY": true, "access-token": true,
		"client-secret": true, "password": true, "db-passwd": true, "pass": true,
		"keyboard": false, "max-tokens": false, "keyfile": false, "key-file": false,
		"no-token-check": false, "no-key": false, "port": false, "monkey": false,
	} {
		if got := secretFlagName(name); got != want {
			t.Errorf("secretFlagName(%q) = %v, want %v", name, got, want)
		}
	}
}

func TestArgSecretsLeavesNonSecretFlagsAlone(t *testing.T) {
	srv := map[string]any{"command": "x", "args": []any{"--keyboard", "hello", "--max-tokens", "100", "--keyfile", "/p/k.pem", "--no-token-check", "pos", "--token", "--next"}}
	if got := argSecrets(srv); len(got) != 0 {
		t.Errorf("argSecrets = %v, want none", got)
	}
}

func TestServerSecretKeysIgnoresPlaceholdersAndTheWrapper(t *testing.T) {
	srv := map[string]any{"command": "aval", "args": []any{"secrets", "exec", "GH_TOKEN=srv.GH_TOKEN", "--", "x", "--token={{secret:srv.token}}", "--api-key", "{{secret:srv.api-key}}"}}
	if got := serverSecretKeys(srv); len(got) != 0 {
		t.Errorf("serverSecretKeys = %v, want none", got)
	}
}
