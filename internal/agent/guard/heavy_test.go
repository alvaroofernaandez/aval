package guard

import (
	"encoding/json"
	"io/fs"
	"path/filepath"
	"strings"
	"testing"
)

func TestHeavyJobsGoThroughTheQueue(t *testing.T) {
	c := ctx
	c.Heavy = func() bool { return true }
	for cmd, want := range map[string]string{
		"pnpm test": ruleHeavy,
		"cd /r && pnpm -r --filter web run test:ci": ruleHeavy,
		"npm --prefix apps/api run build":           ruleHeavy,
		"pnpm exec jest --config test/jest.json":    ruleHeavy,
		"npx vitest run --maxWorkers=2":             ruleHeavy,
		"CI=1 pnpm turbo run test --concurrency=2":  ruleHeavy,
		"turbo build": ruleHeavy,
		"next build":  ruleHeavy,
		"apps/android/gradlew -p apps/android :app:testDebugUnitTest --continue": ruleHeavy,
		"docker buildx build --platform linux/amd64 .":                           ruleHeavy,
		"docker compose up -d --build":                                           ruleHeavy,
		"go test ./...":                                                          ruleHeavy,
		"rtk proxy pnpm test":                                                    ruleHeavy,
		"AVAL_HEAVY=1 pnpm test":                                                 ruleHeavy,
		"cargo test":                                                             ruleHeavy,
		"bash -c 'pnpm build'":                                                   ruleHeavy,
		"hc run --bg --name tests --cwd /r -- pnpm test":                         ruleHeavy,
		"hc run --bg --name tests -- zsh -ic 'pnpm test'":                        ruleHeavy,

		"aval heavy run -- pnpm test":                                 "",
		"~/.local/bin/aval heavy run pnpm test":                       "",
		"aval heavy run -- bash -c 'cd /r && pnpm build'":             "",
		"hc run --bg --name t -- aval heavy run -- pnpm test":         "",
		"hc run --bg --name t -- zsh -ic 'aval heavy run pnpm build'": "",
		"pnpm vitest run src/a.test.ts":                               "",
		"pnpm test src/a.spec.ts":                                     "",
		"go test ./internal/agent/guard":                              "",
		"pnpm install":                                                "",
		"pnpm dev":                                                    "",
		"turbo run dev":                                               "",
		"next dev":                                                    "",
		"./gradlew --stop":                                            "",
		"docker compose up -d":                                        "",
		"docker ps":                                                   "",
		"echo pnpm test":                                              "",
		"rg 'pnpm test' .":                                            "",
		"git commit -m 'pnpm test'":                                   "",

		// what runs in the queue is still read by every other rule
		"aval heavy run -- rm -rf /":           ruleRm,
		"aval heavy run -- bash -c 'rm -rf /'": ruleRm,
	} {
		f, _ := Check(cmd, c)
		if f.Rule != want {
			t.Errorf("Check(%q) = %q, want %q", cmd, f.Rule, want)
		}
	}
	if f, hit := Check("pnpm test", ctx); hit {
		t.Errorf("denied with no watchdog installed: %+v", f)
	}
}

func TestHookAppliesHeavyOnlyWithTheWatchdogInstalled(t *testing.T) {
	agent := filepath.Join("/home/u", "agent.plist")
	for _, installed := range []bool{true, false} {
		stats := 0
		o := RunOptions{
			Home: "/home/u", Getenv: func(string) string { return "" }, HeavyAgent: agent,
			ReadFile: func(string) ([]byte, error) { return nil, fs.ErrNotExist },
			Exists: func(p string) bool {
				if p == agent {
					stats++
				}
				return p == agent && installed
			},
		}
		run := func(cmd string) string {
			in, err := json.Marshal(map[string]any{"cwd": "/work/proj", "tool_name": "Bash", "tool_input": map[string]string{"command": cmd}})
			if err != nil {
				t.Fatal(err)
			}
			var out strings.Builder
			Run(strings.NewReader(string(in)), &out, o)
			return out.String()
		}
		if got := run("git status"); got != "" || stats != 0 {
			t.Errorf("a light command cost %d stats and said %q", stats, got)
		}
		got := run("pnpm test")
		if denied := strings.Contains(got, `"permissionDecision":"deny"`); denied != installed {
			t.Errorf("installed=%v: %q", installed, got)
		}
		if installed && (!strings.Contains(got, "aval heavy run -- ") || strings.Contains(got, "guard.allow")) {
			t.Errorf("the reason must give the queue command, not the allow-list: %q", got)
		}
	}
}
