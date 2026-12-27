package heavy

import (
	"reflect"
	"strings"
	"testing"
)

const gb = 1 << 30

// The second crash of 2026-12-27, reduced: turbo running jest, a Gradle
// daemon, a dev server, and what must survive.
const crashed = `    1     0    9000 /sbin/launchd
  100     1  380000 claude --resume panel run jest in /x/node_modules/jest/bin/jest.js
  101   100    3000 /bin/bash /tmp/s/verify2.sh
  102   101   90000 node /opt/pnpm/bin/pnpm.cjs turbo run test
  103   102   60000 /r/node_modules/turbo-darwin-arm64/bin/turbo run test
  104   103   80000 node /opt/pnpm/bin/pnpm.cjs run test
  105   104  300000 node --max-old-space-size=4096 /r/node_modules/.pnpm/jest@30/node_modules/jest/bin/jest.js
  106   105 2097152 /usr/local/bin/node /r/node_modules/.pnpm/jest-worker@30/node_modules/jest-worker/build/workers/processChild.js
  107   105 2097152 /usr/local/bin/node /r/node_modules/.pnpm/jest-worker@30/node_modules/jest-worker/build/workers/processChild.js
  200     1 1500000 /jdk/bin/java -Xmx2g -cp /g/lib/gradle-daemon-main.jar org.gradle.launcher.daemon.bootstrap.GradleDaemon 9.1
  201   200  900000 /jdk/bin/java worker.org.gradle.process.internal.worker.GradleWorkerMain
  300   100  700000 next-server (v16.4.5)
  400   100   90000 node /n/node_modules/@upstash/context7-mcp/dist/index.js
  401   100   90000 node /n/node_modules/next-devtools-mcp/dist/index.js
  500     1  600000 /Applications/Brave Browser.app/Contents/MacOS/Brave Browser
  501     1  500000 /Applications/Herdr.app/Contents/MacOS/Herdr
  502     1  400000 /jdk/bin/java -jar /srv/minecraft.jar
  503     1  566000 /System/x/com.apple.Virtualization.VirtualMachine
`

func TestTrees(t *testing.T) {
	var got [][]int
	for _, tr := range Trees(ParsePS(crashed)) {
		got = append(got, tr.PIDs)
	}
	want := [][]int{{103, 104, 105, 106, 107}, {200, 201}, {300}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("trees = %v, want %v", got, want)
	}
}

func TestIsJob(t *testing.T) {
	for cmd, want := range map[string]bool{
		"node (vitest 3)":                                             true,
		"node /r/node_modules/.bin/vitest run":                        true,
		"node -r /x/hook.js /r/node_modules/next/dist/bin/next build": true,
		"go test ./...":                                               true,
		"/w/target/debug/build/rustc":                                 true,
		"gopls serve":                                                 false,
		"go version":                                                  false,
		"node /srv/app/server.js":                                     false,
		"node /srv/app/server.js /r/node_modules/jest/x":              false,
		"claude -p fix jest in /r/node_modules/jest/bin":              false,
		"zsh -c eval 'pnpm vitest run'":                               false,
	} {
		if got := isJob(cmd); got != want {
			t.Errorf("isJob(%q) = %v, want %v", cmd, got, want)
		}
	}
}

func TestPick(t *testing.T) {
	big, small := Tree{Root: Proc{PID: 1}, RSS: 5 * gb}, Tree{Root: Proc{PID: 2}, RSS: 2 * gb}
	l := DefaultLimits(16 * gb)
	for _, c := range []struct {
		name  string
		trees []Tree
		free  int
		pid   int
	}{
		{"one job inside both limits", []Tree{big}, 40, 0},
		{"together over the limit", []Tree{big, small}, 40, 1},
		{"memory almost gone", []Tree{small}, 19, 2},
		{"at the memory limit", []Tree{small}, 20, 0},
		{"ending a tiny tree would not help", []Tree{{Root: Proc{PID: 3}, RSS: 100 << 20}}, 5, 0},
		{"nothing to end", nil, 1, 0},
	} {
		got, why, ok := Pick(c.trees, c.free, l)
		if got.Root.PID != c.pid || ok != (c.pid != 0) || ok != (why != "") {
			t.Errorf("%s: picked %d, %q, %v; want %d", c.name, got.Root.PID, why, ok, c.pid)
		}
	}
}

func TestParsePSSkipsJunk(t *testing.T) {
	if got := ParsePS("x y z w\n 1 2\n"); len(got) != 0 {
		t.Fatalf("parsed %v", got)
	}
	if got := ParsePS(crashed)[1]; got.RSS != 380000<<10 || !strings.HasPrefix(got.Cmd, "claude") {
		t.Fatalf("got %+v", got)
	}
}
