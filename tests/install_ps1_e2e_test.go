package tests

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

// End to end: install.ps1 runs in PowerShell against a Go HTTP server that
// serves a release laid out like GitHub's (/<tag>/<asset>), correct or
// tampered. The `installer` job in ci.yml runs these on windows-latest, the
// only host where the extracted aval.exe can also run. Elsewhere the tests
// that reach the version check skip, and the rest need pwsh.

const installTag = "v0.0.0-rc.1"

type fakeRelease struct {
	srv  *httptest.Server
	mu   sync.Mutex
	hits []string
}

func (r *fakeRelease) requested() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]string(nil), r.hits...)
}

// serveRelease serves the zips and SHA256SUMS of installTag. tamperZip changes
// a byte after the checksums were computed; tamperSums changes a hash.
func serveRelease(t *testing.T, tamperZip, tamperSums bool) *fakeRelease {
	t.Helper()
	bin, err := os.ReadFile(buildInstallTestBinary(t))
	if err != nil {
		t.Fatal(err)
	}
	var zb bytes.Buffer
	zw := zip.NewWriter(&zb)
	w, _ := zw.Create("aval.exe")
	w.Write(bin)
	zw.Close()
	good := zb.Bytes()

	number := strings.TrimPrefix(installTag, "v")
	files := map[string][]byte{}
	var sums strings.Builder
	for _, arch := range []string{"amd64", "arm64"} {
		name := fmt.Sprintf("aval_%s_windows_%s.zip", number, arch)
		sum := sha256.Sum256(good)
		hash := hex.EncodeToString(sum[:])
		if tamperSums {
			hash = strings.Repeat("0", 64)
		}
		fmt.Fprintf(&sums, "%s  %s\n", hash, name)
		served := append([]byte(nil), good...)
		if tamperZip {
			served[len(served)-1] ^= 0xff
		}
		files[name] = served
	}
	files["SHA256SUMS"] = []byte(sums.String())

	rel := &fakeRelease{}
	rel.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rel.mu.Lock()
		rel.hits = append(rel.hits, r.URL.Path)
		rel.mu.Unlock()
		name, ok := strings.CutPrefix(r.URL.Path, "/"+installTag+"/")
		body, found := files[name]
		if !ok || !found {
			http.NotFound(w, r)
			return
		}
		w.Write(body)
	}))
	t.Cleanup(rel.srv.Close)
	return rel
}

// buildInstallTestBinary builds an aval whose version is installTag, for the
// host OS, so the script's `aval version` check has something real to run.
func buildInstallTestBinary(t *testing.T) string {
	t.Helper()
	if _, err := exec.LookPath("go"); err != nil {
		t.Skip("go toolchain not installed")
	}
	out := filepath.Join(t.TempDir(), "aval"+exeSuffix)
	cmd := exec.Command("go", "build", "-buildvcs=false", "-ldflags", "-X main.version="+strings.TrimPrefix(installTag, "v"), "-o", out, "./cmd/aval")
	cmd.Dir = repo
	if b, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("go build: %v\n%s", err, b)
	}
	return out
}

func powershell(t *testing.T) string {
	t.Helper()
	for _, n := range []string{"pwsh", "powershell"} {
		if path, err := exec.LookPath(n); err == nil {
			return path
		}
	}
	// The installer job sets this so a missing shell fails instead of skipping.
	if os.Getenv("AVAL_REQUIRE_INSTALLER") != "" {
		t.Fatal("neither pwsh nor powershell is installed")
	}
	t.Skip("neither pwsh nor powershell is installed")
	return ""
}

// runInstaller runs install.ps1 with stdin closed (non-interactive) and
// returns the result, the install dir and how long it took.
func runInstaller(t *testing.T, rel *fakeRelease, extra ...string) (result, string, time.Duration) {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "bin")
	args := append([]string{"-NoProfile", "-NonInteractive", "-ExecutionPolicy", "Bypass", "-File", p("install.ps1"),
		"-Version", installTag, "-Dir", dir, "-BaseUrl", rel.srv.URL}, extra...)
	start := time.Now()
	r := run(repo, nil, "", powershell(t), args...)
	return r, dir, time.Since(start)
}

func requireNothingInstalled(t *testing.T, dir string) {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err == nil && len(entries) != 0 {
		var names []string
		for _, e := range entries {
			names = append(names, e.Name())
		}
		t.Errorf("install dir must stay empty after a rejected download, found %v", names)
	}
}

// AC-1 and the performance budget: installs the pinned tag, `aval version`
// prints it, the whole run is under 30 s and hashing under 2 s.
func TestInstallPs1InstallsThePinnedTag(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("the extracted aval.exe only runs on Windows; the installer job covers it")
	}
	rel := serveRelease(t, false, false)
	r, dir, took := runInstaller(t, rel)
	if r.Code != 0 {
		t.Fatalf("exit %d\nstdout: %s\nstderr: %s", r.Code, r.Stdout, r.Stderr)
	}
	if !strings.Contains(r.Stdout, "aval "+strings.TrimPrefix(installTag, "v")) {
		t.Errorf("aval version must print the tag; stdout: %s", r.Stdout)
	}
	if !exists(filepath.Join(dir, "aval.exe")) {
		t.Error("aval.exe must be in -Dir")
	}
	if took > 30*time.Second {
		t.Errorf("install took %s, budget is 30s", took)
	}
	m := regexp.MustCompile(`sha256 verified in (\d+) ms`).FindStringSubmatch(r.Stdout)
	if m == nil {
		t.Fatalf("the script must report how long hashing took; stdout: %s", r.Stdout)
	}
	if ms, _ := strconv.Atoi(m[1]); ms > 2000 {
		t.Errorf("hashing took %d ms, budget is 2000", ms)
	}
	t.Logf("install took %s, hashing %s ms", took, m[1])
}

// AC-2: a tampered zip or SHA256SUMS aborts before extracting anything.
func TestInstallPs1RejectsATamperedRelease(t *testing.T) {
	for name, c := range map[string]struct{ zip, sums bool }{"zip": {true, false}, "sums": {false, true}} {
		t.Run(name, func(t *testing.T) {
			rel := serveRelease(t, c.zip, c.sums)
			r, dir, _ := runInstaller(t, rel, "-Architecture", "amd64")
			if r.Code == 0 {
				t.Fatalf("a tampered %s must fail; stdout: %s", name, r.Stdout)
			}
			if !strings.Contains(r.Out(), "SHA256 mismatch") {
				t.Errorf("the abort must come from the checksum comparison; output: %s", r.Out())
			}
			requireNothingInstalled(t, dir)
		})
	}
}

// AC-5: -Architecture picks the matching archive from the same tag.
func TestInstallPs1SelectsTheArchive(t *testing.T) {
	for _, arch := range []string{"amd64", "arm64"} {
		t.Run(arch, func(t *testing.T) {
			rel := serveRelease(t, false, false)
			runInstaller(t, rel, "-Architecture", arch)
			want := fmt.Sprintf("/%s/aval_%s_windows_%s.zip", installTag, strings.TrimPrefix(installTag, "v"), arch)
			got := rel.requested()
			var hitZip, hitSums bool
			for _, h := range got {
				hitZip = hitZip || h == want
				hitSums = hitSums || h == "/"+installTag+"/SHA256SUMS"
				if strings.HasSuffix(h, ".zip") && h != want {
					t.Errorf("downloaded %s, want only %s", h, want)
				}
			}
			if !hitZip || !hitSums {
				t.Errorf("requests %v must include %s and SHA256SUMS", got, want)
			}
		})
	}
}

// AC-4: nothing changes the user PATH unless the caller consents.
func TestInstallPs1LeavesPathAloneWithoutConsent(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("the PATH step comes after the version check, which needs aval.exe to run")
	}
	rel := serveRelease(t, false, false)
	r, _, _ := runInstaller(t, rel)
	if !strings.Contains(r.Stdout, "PATH was not changed") {
		t.Errorf("non-interactive run must leave PATH alone and say so; stdout: %s\nstderr: %s", r.Stdout, r.Stderr)
	}
}

func TestInstallPs1RejectsAnUntaggedVersion(t *testing.T) {
	rel := serveRelease(t, false, false)
	dir := filepath.Join(t.TempDir(), "bin")
	r := run(repo, nil, "", powershell(t), "-NoProfile", "-NonInteractive", "-File", p("install.ps1"),
		"-Version", "main", "-Dir", dir, "-BaseUrl", rel.srv.URL)
	if r.Code == 0 {
		t.Error("-Version main must be rejected")
	}
	if n := len(rel.requested()); n != 0 {
		t.Errorf("nothing may be downloaded for a bad version, got %d requests", n)
	}
}
