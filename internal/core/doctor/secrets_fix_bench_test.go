package doctor

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/alvaroofernaandez/aval/internal/core/secrets"
)

// BenchmarkMigrateSecrets10Servers is the #138 budget: doctor --security --fix
// over ten servers (stdio env, http header and flag value) in under 1 s, with
// the in-memory store. tests/secrets_budget_test.go gates it.
func BenchmarkMigrateSecrets10Servers(b *testing.B) {
	var servers []string
	for i := range 10 {
		switch i % 3 {
		case 0:
			servers = append(servers, fmt.Sprintf(`"s%d":{"command":"npx","args":["-y","m%d"],"env":{"API_TOKEN":"tok-%d"}}`, i, i, i))
		case 1:
			servers = append(servers, fmt.Sprintf(`"s%d":{"type":"http","url":"https://x/%d","headers":{"Authorization":"Bearer tok-%d"}}`, i, i, i))
		default:
			servers = append(servers, fmt.Sprintf(`"s%d":{"command":"srv","args":["--token=tok-%d"]}`, i, i))
		}
	}
	cfg := `{"mcpServers":{` + strings.Join(servers, ",") + `}}`
	for b.Loop() {
		b.StopTimer()
		repo, home := b.TempDir(), b.TempDir()
		for p, body := range map[string]string{
			filepath.Join(repo, ".mcp.json"):                   cfg,
			filepath.Join(repo, "config/claude/settings.json"): `{}`,
			filepath.Join(home, ".claude/settings.json"):       `{}`,
		} {
			if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
				b.Fatal(err)
			}
			if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
				b.Fatal(err)
			}
		}
		opt := Options{Repo: repo, Home: home, GOOS: "linux", Security: true}
		b.StartTimer()
		moved, err := MigrateSecrets(opt, secrets.NewMemory(), func(string, []byte) error { return nil })
		if err != nil || len(moved) != 10 {
			b.Fatalf("moved %d servers, err %v; want 10", len(moved), err)
		}
	}
}
