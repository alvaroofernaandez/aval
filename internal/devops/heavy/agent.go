package heavy

import (
	"bytes"
	"encoding/xml"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

// AgentLabel is the LaunchAgent of the watchdog and its plist's base name.
const AgentLabel = "dev.aval.heavy-watch"

// AgentPath is the plist of the watchdog. While it exists, the guard sends
// heavy jobs to the queue.
func AgentPath(home string) string {
	return filepath.Join(home, "Library", "LaunchAgents", AgentLabel+".plist")
}

// Install writes the LaunchAgent and starts it, replacing a running one.
func Install(home, bin, log string, uid int, run func(name string, args ...string) error, sleep func(time.Duration)) error {
	file := AgentPath(home)
	for _, d := range []string{filepath.Dir(file), filepath.Dir(log)} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			return err
		}
	}
	if err := os.WriteFile(file, []byte(agentPlist(bin, log)), 0o644); err != nil {
		return err
	}
	domain := fmt.Sprintf("gui/%d", uid)
	_ = run("launchctl", "bootout", domain+"/"+AgentLabel) // fails when it was not loaded
	var err error
	for range 5 { // launchd refuses a new one until the old one is gone
		if err = run("launchctl", "bootstrap", domain, file); err == nil {
			return nil
		}
		sleep(time.Second)
	}
	_ = os.Remove(file) // the guard must not demand a queue nobody watches
	return fmt.Errorf("load %s: %w", AgentLabel, err)
}

// agentPlist runs the watchdog for ever. Interactive keeps launchd from
// slowing it down exactly when the machine is under pressure.
func agentPlist(bin, log string) string {
	esc := func(s string) string {
		var b bytes.Buffer
		_ = xml.EscapeText(&b, []byte(s))
		return b.String()
	}
	return fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
  <key>Label</key><string>%s</string>
  <key>ProgramArguments</key>
  <array>
    <string>%s</string>
    <string>heavy</string>
    <string>watch</string>
  </array>
  <key>RunAtLoad</key><true/>
  <key>KeepAlive</key><true/>
  <key>ProcessType</key><string>Interactive</string>
  <key>StandardOutPath</key><string>%s</string>
  <key>StandardErrorPath</key><string>%s</string>
</dict>
</plist>
`, AgentLabel, esc(bin), esc(log), esc(log))
}
