package doctor

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/alvaroofernaandez/aval/internal/core/secrets"
)

func headerMachine(t *testing.T) (Options, string) {
	t.Helper()
	opt := secMachine(t)
	mcp := filepath.Join(opt.Repo, ".mcp.json")
	w(t, mcp, `{"mcpServers":{
	  "api":{"type":"http","url":"https://x.test/mcp?a=1&b=2","headers":{"Authorization":"Bearer `+secret+`","X-Trace":"on"}},
	  "ref":{"type":"sse","url":"https://y.test","headers":{"Authorization":"${TOKEN}"}}}}`)
	return opt, mcp
}

func readServer(t *testing.T, path, name string) map[string]any {
	t.Helper()
	doc, err := readJSON(path)
	if err != nil {
		t.Fatal(err)
	}
	srv, _ := doc["mcpServers"].(map[string]any)[name].(map[string]any)
	return srv
}

func TestMigrateSecretsMovesHeadersToTheStore(t *testing.T) {
	opt, mcp := headerMachine(t)
	store := secrets.NewMemory()
	moved, err := MigrateSecrets(opt, store, func(string, []byte) error { return nil })
	if err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(mcp)
	if strings.Contains(string(b), secret) {
		t.Errorf("the value is still in the file:\n%s", b)
	}
	if v, err := store.Get("api.Authorization"); err != nil || v != "Bearer "+secret {
		t.Errorf("store = %q, %v; want the header value under api.Authorization", v, err)
	}
	srv := readServer(t, mcp, "api")
	if got := srv["headersHelper"]; got != "aval secrets headers Authorization=api.Authorization" {
		t.Errorf("headersHelper = %v", got)
	}
	h, _ := srv["headers"].(map[string]any)
	if _, ok := h["Authorization"]; ok || h["X-Trace"] != "on" {
		t.Errorf("headers = %v, want only X-Trace left", h)
	}
	if ref := readServer(t, mcp, "ref"); ref["headersHelper"] != nil {
		t.Errorf("a ${VAR} header was rewritten: %v", ref)
	}
	if len(moved) != 1 || moved[0] != (Moved{"api", "Authorization", "api.Authorization"}) {
		t.Errorf("moved = %v", moved)
	}
}

func TestMigrateSecretsDropsEmptyHeadersAndIsIdempotent(t *testing.T) {
	opt := secMachine(t)
	mcp := filepath.Join(opt.Repo, ".mcp.json")
	w(t, mcp, `{"mcpServers":{"api":{"type":"http","url":"https://x.test","headers":{"Authorization":"Bearer `+secret+`"}}}}`)
	store := secrets.NewMemory()
	if _, err := MigrateSecrets(opt, store, func(string, []byte) error { return nil }); err != nil {
		t.Fatal(err)
	}
	if _, ok := readServer(t, mcp, "api")["headers"]; ok {
		t.Error("empty headers should be dropped")
	}
	first, _ := os.ReadFile(mcp)
	calls := 0
	moved, err := MigrateSecrets(opt, store, func(string, []byte) error { calls++; return nil })
	if err != nil {
		t.Fatal(err)
	}
	second, _ := os.ReadFile(mcp)
	if string(first) != string(second) || len(moved) != 0 || calls != 0 {
		t.Errorf("second run changed something: moved=%v backups=%d", moved, calls)
	}
}

func TestMigrateSecretsAppendsToAnAvalHeadersHelper(t *testing.T) {
	opt := secMachine(t)
	mcp := filepath.Join(opt.Repo, ".mcp.json")
	w(t, mcp, `{"mcpServers":{"api":{"type":"http","url":"https://x.test","headersHelper":"aval secrets headers Authorization=api.Authorization","headers":{"X-Api-Key":"`+secret+`"}}}}`)
	if _, err := MigrateSecrets(opt, secrets.NewMemory(), func(string, []byte) error { return nil }); err != nil {
		t.Fatal(err)
	}
	want := "aval secrets headers Authorization=api.Authorization,X-Api-Key=api.X-Api-Key"
	if got := readServer(t, mcp, "api")["headersHelper"]; got != want {
		t.Errorf("headersHelper = %v, want %s", got, want)
	}
}

func TestMigrateSecretsLeavesHeadersWhenAnotherHelperOwnsThem(t *testing.T) {
	opt := secMachine(t)
	mcp := filepath.Join(opt.Repo, ".mcp.json")
	w(t, mcp, `{"mcpServers":{"api":{"type":"http","url":"https://x.test","headersHelper":"./my-helper.sh","headers":{"Authorization":"Bearer `+secret+`"}}}}`)
	before, _ := os.ReadFile(mcp)
	moved, err := MigrateSecrets(opt, secrets.NewMemory(), func(string, []byte) error { return nil })
	if err != nil {
		t.Fatal(err)
	}
	if after, _ := os.ReadFile(mcp); string(before) != string(after) || len(moved) != 0 {
		t.Errorf("a foreign headersHelper must be left alone: moved=%v\n%s", moved, after)
	}
}

func TestMigrateSecretsSnapshotCoversHeaders(t *testing.T) {
	opt, _ := headerMachine(t)
	var snap []byte
	if _, err := MigrateSecrets(opt, secrets.NewMemory(), func(_ string, r []byte) error { snap = r; return nil }); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(snap), secret) || !strings.Contains(string(snap), "<keychain:api.Authorization>") {
		t.Errorf("snapshot should hold a placeholder, not the header value:\n%s", snap)
	}
}

func TestServerSecretKeysFlagsAuthorizationHeaders(t *testing.T) {
	srv := map[string]any{"headers": map[string]any{
		"Authorization": "Bearer " + secret, "Proxy-Authorization": "${P}", "X-Trace": "on"}}
	got := serverSecretKeys(srv)
	if len(got) != 1 || got[0] != "Authorization" {
		t.Errorf("serverSecretKeys = %v, want [Authorization]", got)
	}
}
