package tests

import (
	"os"
	"regexp"
	"strings"
	"testing"
)

// install.ps1 is the one non-Go file the repo allows (PowerShell is the only
// interpreter guaranteed on Windows). These guards read it as text; the
// end-to-end behaviour is in install_ps1_e2e_test.go.

func installScript(t *testing.T) string {
	t.Helper()
	b, err := os.ReadFile(p("install.ps1"))
	if err != nil {
		t.Fatalf("install.ps1 must exist at the repository root: %v", err)
	}
	return string(b)
}

// codeOnly drops comment lines so a sentence like "never Invoke-Expression"
// in a comment does not trip the guard.
func codeOnly(s string) string {
	var out []string
	for _, l := range strings.Split(s, "\n") {
		if strings.HasPrefix(strings.TrimSpace(l), "#") {
			continue
		}
		out = append(out, l)
	}
	return strings.Join(out, "\n")
}

// AC-3: no Invoke-Expression, no iex, nothing downloaded without a tag.
func TestInstallPs1NeverEvaluatesDownloadedCode(t *testing.T) {
	code := codeOnly(installScript(t))
	for _, re := range []string{`(?i)invoke-expression`, `(?i)\biex\b`, `(?i)\|\s*iex`} {
		if regexp.MustCompile(re).MatchString(code) {
			t.Errorf("install.ps1 must not match %s", re)
		}
	}
}

func TestInstallPs1OnlyDownloadsATag(t *testing.T) {
	code := codeOnly(installScript(t))
	if !strings.Contains(code, `^v\d+\.\d+\.\d+(-(rc|beta)\.\d+)?$`) {
		t.Error("install.ps1 must validate -Version against the vX.Y.Z[-rc.N|-beta.N] pattern")
	}
	for _, bad := range []string{"/releases/latest/download", "/archive/refs/heads", "/main/", "refs/heads"} {
		if strings.Contains(code, bad) {
			t.Errorf("install.ps1 must not download from a moving ref (%s)", bad)
		}
	}
	if !strings.Contains(code, "'https://github.com/alvaroofernaandez/aval/releases/download'") || !strings.Contains(code, "$BaseUrl/$Version/") {
		t.Error("install.ps1 must download from <releases/download>/<tag>/")
	}
}

// AC-5: both Windows targets, named as GoReleaser names them.
func TestInstallPs1SupportsBothWindowsArchitectures(t *testing.T) {
	code := codeOnly(installScript(t))
	for _, want := range []string{"amd64", "arm64", "aval_${Number}_windows_${Arch}.zip", "SHA256SUMS"} {
		if !strings.Contains(code, want) {
			t.Errorf("install.ps1 must contain %q", want)
		}
	}
}

// AC-4: no elevation, no machine-wide changes, TLS 1.2 or higher.
func TestInstallPs1NeedsNoAdministrator(t *testing.T) {
	s := installScript(t)
	code := codeOnly(s)
	for _, bad := range []string{"RunAs", "#Requires -RunAsAdministrator", "Machine", "HKLM", "Start-Process"} {
		if strings.Contains(s, bad) {
			t.Errorf("install.ps1 must not contain %q", bad)
		}
	}
	if !strings.Contains(code, "[System.EnvironmentVariableTarget]::User") {
		t.Error("install.ps1 must change only the user PATH")
	}
	if !strings.Contains(code, "Tls12") {
		t.Error("install.ps1 must require TLS 1.2 or higher")
	}
}

// AC-2: the checksum is compared before anything is extracted.
func TestInstallPs1VerifiesBeforeExtracting(t *testing.T) {
	code := codeOnly(installScript(t))
	hash := strings.Index(code, "Get-FileHash")
	extract := strings.Index(code, "ExtractToDirectory")
	if hash < 0 || extract < 0 {
		t.Fatalf("install.ps1 must hash (%d) and extract (%d)", hash, extract)
	}
	if hash > extract {
		t.Error("Get-FileHash must come before the extraction")
	}
	if !strings.Contains(code, "-Algorithm SHA256") || !strings.Contains(code, "Remove-Item") {
		t.Error("install.ps1 must use SHA256 and delete the archive on a mismatch")
	}
}
