package shot

import (
	"errors"
	"strings"
	"testing"
)

func has(paths ...string) func(string) bool {
	return func(p string) bool {
		for _, x := range paths {
			if x == p {
				return true
			}
		}
		return false
	}
}

func noEnv(string) string { return "" }

func TestDetect_FindsEachBrowserPerOS(t *testing.T) {
	cases := []struct{ goos, path string }{
		{"darwin", "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome"},
		{"darwin", "/Applications/Brave Browser.app/Contents/MacOS/Brave Browser"},
		{"darwin", "/Applications/Microsoft Edge.app/Contents/MacOS/Microsoft Edge"},
		{"darwin", "/Applications/Chromium.app/Contents/MacOS/Chromium"},
		{"linux", "/usr/bin/google-chrome"},
		{"linux", "/usr/bin/chromium"},
		{"linux", "/snap/bin/chromium"},
		{"linux", "/usr/bin/brave-browser"},
		{"linux", "/usr/bin/microsoft-edge"},
		{"windows", `C:\Program Files\Google\Chrome\Application\chrome.exe`},
		{"windows", `C:\Program Files (x86)\Microsoft\Edge\Application\msedge.exe`},
		{"windows", `C:\Program Files\BraveSoftware\Brave-Browser\Application\brave.exe`},
	}
	for _, c := range cases {
		got, err := Detect(c.goos, noEnv, has(c.path))
		if err != nil || got != c.path {
			t.Errorf("%s %s: got %q, err %v", c.goos, c.path, got, err)
		}
	}
}

func TestDetect_EnvWinsAndMustExist(t *testing.T) {
	env := func(k string) string {
		if k == "AVAL_BROWSER" {
			return "/opt/mine/chrome"
		}
		return ""
	}
	got, err := Detect("linux", env, has("/opt/mine/chrome", "/usr/bin/chromium"))
	if err != nil || got != "/opt/mine/chrome" {
		t.Fatalf("got %q, err %v", got, err)
	}
	// A wrong $AVAL_BROWSER is an error, not a silent fallback to another browser.
	if _, err := Detect("linux", env, has("/usr/bin/chromium")); err == nil || !strings.Contains(err.Error(), "/opt/mine/chrome") {
		t.Fatalf("err %v, want it to name the bad path", err)
	}
}

func TestDetect_NoneIsErrNoBrowserWithAdvice(t *testing.T) {
	_, err := Detect("linux", noEnv, has())
	if !errors.Is(err, ErrNoBrowser) || !strings.Contains(err.Error(), "AVAL_BROWSER") {
		t.Fatalf("err %v, want ErrNoBrowser pointing at AVAL_BROWSER", err)
	}
}
