package shot

import (
	"errors"
	"fmt"
)

// ErrNoBrowser is the absence of a Chromium-based browser.
var ErrNoBrowser = errors.New("no Chromium-based browser found")

// ErrBadBrowser is an $AVAL_BROWSER that does not point at a file.
var ErrBadBrowser = errors.New("AVAL_BROWSER does not exist")

const noBrowserAdvice = "install Chrome, Brave, Edge or Chromium, or set AVAL_BROWSER to its executable; without a browser nothing is rendered, so this is not a pass"

// Detect returns the browser to render with: $AVAL_BROWSER, else the first
// known install of Chrome, Brave, Edge or Chromium for goos. exists reports
// whether a path is an executable file. A $AVAL_BROWSER that does not exist is
// an error: it never falls back to another browser.
func Detect(goos string, getenv func(string) string, exists func(string) bool) (string, error) {
	if p := getenv("AVAL_BROWSER"); p != "" {
		if !exists(p) {
			return "", fmt.Errorf("%w: %s", ErrBadBrowser, p)
		}
		return p, nil
	}
	for _, p := range candidates(goos, getenv) {
		if exists(p) {
			return p, nil
		}
	}
	return "", fmt.Errorf("%w: %s", ErrNoBrowser, noBrowserAdvice)
}

func candidates(goos string, getenv func(string) string) []string {
	switch goos {
	case "darwin":
		return []string{
			"/Applications/Google Chrome.app/Contents/MacOS/Google Chrome",
			"/Applications/Brave Browser.app/Contents/MacOS/Brave Browser",
			"/Applications/Microsoft Edge.app/Contents/MacOS/Microsoft Edge",
			"/Applications/Chromium.app/Contents/MacOS/Chromium",
		}
	case "windows":
		return windowsCandidates(getenv)
	}
	return []string{
		"/usr/bin/google-chrome", "/usr/bin/google-chrome-stable", "/usr/bin/chromium", "/usr/bin/chromium-browser",
		"/snap/bin/chromium", "/usr/bin/brave-browser", "/usr/bin/microsoft-edge",
	}
}

func windowsCandidates(getenv func(string) string) []string {
	bases := []string{}
	for _, v := range []struct{ name, dflt string }{
		{"ProgramFiles", `C:\Program Files`}, {"ProgramFiles(x86)", `C:\Program Files (x86)`}, {"LocalAppData", ""},
	} {
		b := getenv(v.name)
		if b == "" {
			b = v.dflt
		}
		if b != "" {
			bases = append(bases, b)
		}
	}
	rel := []string{
		`\Google\Chrome\Application\chrome.exe`,
		`\BraveSoftware\Brave-Browser\Application\brave.exe`,
		`\Microsoft\Edge\Application\msedge.exe`,
		`\Chromium\Application\chrome.exe`,
	}
	var out []string
	for _, r := range rel {
		for _, b := range bases {
			out = append(out, b+r)
		}
	}
	return out
}
