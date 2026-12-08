package tests

import (
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strings"
	"testing"
)

// install.manifest is the single source of truth for what gets installed and
// where. The contract: it parses, every group declares a platform and a label,
// every source exists, and the Go installer installs exactly what it says.
// TestManifestMatchesWhatTheInstallerInstalls doubles as the real-binary smoke
// for `aval install --yes --dry-run`.

type manifestEntry struct{ src, dest, group string }

type manifestDoc struct {
	groups       []string
	platforms    map[string]string
	labels       map[string]string
	entries      []manifestEntry
	fanoutSource string
	fanoutGroup  string
	fanoutDests  []string
	// profiles maps a [profile.<id>] to its groups; profileIDs keeps file order.
	profiles   map[string][]string
	profileIDs []string
}

// applies reports whether a group is installed on this OS: Windows takes only
// the platforms = all groups.
func (m manifestDoc) applies(group string) bool {
	return runtime.GOOS != "windows" || m.platforms[group] == "all"
}

var (
	reSection = regexp.MustCompile(`^\[(profile\.)?([a-z-]+)\]$`)
	reKV      = regexp.MustCompile(`^([a-z-]+)\s*=\s*(.*)$`)
)

func parseManifest(text string) manifestDoc {
	m := manifestDoc{platforms: map[string]string{}, labels: map[string]string{}, profiles: map[string][]string{}}
	cur, prof := "", ""
	for _, raw := range strings.Split(text, "\n") {
		line := strings.TrimSpace(raw)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if s := reSection.FindStringSubmatch(line); s != nil {
			if s[1] != "" {
				cur, prof = "", s[2]
				m.profileIDs = append(m.profileIDs, prof)
				continue
			}
			cur, prof = s[2], ""
			m.groups = append(m.groups, cur)
			continue
		}
		if prof != "" {
			if kv := reKV.FindStringSubmatch(line); kv != nil && kv[1] == "groups" {
				m.profiles[prof] = strings.Fields(kv[2])
			}
			continue
		}
		if kv := reKV.FindStringSubmatch(line); kv != nil {
			k, v := kv[1], strings.TrimSpace(kv[2])
			switch k {
			case "platforms":
				m.platforms[cur] = strings.Fields(v + " ")[0]
			case "label":
				m.labels[cur] = v
			case "fanout-source":
				m.fanoutSource = v
				m.fanoutGroup = cur
			case "fanout-dests":
				m.fanoutDests = strings.Fields(v)
			}
			continue
		}
		if f := strings.Fields(line); len(f) == 2 {
			m.entries = append(m.entries, manifestEntry{f[0], f[1], cur})
		}
	}
	return m
}

func TestManifestEveryGroupDeclaresPlatformAndLabel(t *testing.T) {
	m := parseManifest(read(t, "install.manifest"))
	isTrue(t, "declares at least one group", len(m.groups) >= 1)
	for _, g := range m.groups {
		if pl := m.platforms[g]; pl != "unix" && pl != "all" {
			t.Errorf("group [%s] has platform %q (want unix or all)", g, pl)
		}
		if m.labels[g] == "" {
			t.Errorf("group [%s] has no label for the TUI", g)
		}
	}
}

// A manifest entry naming a renamed or deleted path makes the installer fail on
// the user's machine, halfway through installing.
func TestManifestEverySourceExists(t *testing.T) {
	m := parseManifest(read(t, "install.manifest"))
	isTrue(t, "manifest has entries", len(m.entries) > 0)
	for _, e := range m.entries {
		if !exists(p(e.src)) {
			t.Errorf("missing source: %s", e.src)
		}
	}
}

// A source that exists only in one checkout (an empty or ignored directory)
// is missing from every fresh clone: CI caught config/opencode/plugins, an
// empty local folder, failing `aval install --yes` on a clean runner.
func TestManifestEverySourceIsTracked(t *testing.T) {
	m := parseManifest(read(t, "install.manifest"))
	for _, e := range m.entries {
		r := run(repo, nil, "", "git", "ls-files", "--", e.src)
		if r.Code == 0 && strings.TrimSpace(r.Out()) == "" {
			t.Errorf("manifest source not tracked by git (missing in a clean clone): %s", e.src)
		}
	}
}

func TestManifestFanoutSourceDirectoryExists(t *testing.T) {
	m := parseManifest(read(t, "install.manifest"))
	isTrue(t, "fanout-source is declared and a directory", m.fanoutSource != "" && isDir(p(m.fanoutSource)))
}

// The heart of it: `aval install --yes --dry-run` prints one destination per line; the
// manifest plus its fan-out must expand to exactly that set.
func TestManifestMatchesWhatTheInstallerInstalls(t *testing.T) {
	m := parseManifest(read(t, "install.manifest"))
	want := m.destinations(t, m.groups)
	got := dryRunDestinations(t, "install", "--yes", "--dry-run", "--repo", repo)
	assertSameDestinations(t, want, got)
	floor := 40
	if runtime.GOOS == "windows" {
		floor = 20 // the terminal groups are not installed there
	}
	isTrue(t, "the destination count is non-trivial", len(got) >= floor)
}

// destinations is what the given groups install on this OS, from the manifest text alone.
func (m manifestDoc) destinations(t *testing.T, groups []string) map[string]bool {
	t.Helper()
	in := map[string]bool{}
	for _, g := range groups {
		in[g] = true
	}
	want := map[string]bool{}
	for _, e := range m.entries {
		if in[e.group] && m.applies(e.group) {
			want[e.dest] = true
		}
	}
	if m.fanoutSource != "" && in[m.fanoutGroup] && m.applies(m.fanoutGroup) {
		for _, d := range m.fanoutDests {
			for _, s := range subdirs(t, m.fanoutSource) {
				want[d+"/"+s] = true
			}
		}
	}
	return want
}

// dryRunDestinations runs the real binary in a throwaway HOME and returns the
// destinations it printed, checking that nothing was written.
func dryRunDestinations(t *testing.T, args ...string) map[string]bool {
	t.Helper()
	home := t.TempDir()
	r := run(repo, isoEnv(home), "", avalBin(t), args...)
	if r.Code != 0 {
		t.Fatalf("aval %v: exit %d, stderr %q", args, r.Code, r.Stderr)
	}
	got := map[string]bool{}
	for _, d := range regexp.MustCompile(`~/\S+`).FindAllString(r.Stdout, -1) {
		got[strings.TrimPrefix(d, "~/")] = true
	}
	if _, err := os.Stat(filepath.Join(home, ".claude")); err == nil {
		t.Errorf("--dry-run created %s/.claude", home)
	}
	return got
}

func assertSameDestinations(t *testing.T, want, got map[string]bool) {
	t.Helper()
	var missing, extra []string
	for d := range want {
		if !got[d] {
			missing = append(missing, d)
		}
	}
	for d := range got {
		if !want[d] {
			extra = append(extra, d)
		}
	}
	sort.Strings(missing)
	sort.Strings(extra)
	if len(missing)+len(extra) > 0 {
		t.Errorf("installer and manifest disagree\n  declared but not installed: %v\n  installed but not declared: %v", missing, extra)
	}
}

// The profiles menu is closed: exactly minimal, web and go, each naming groups
// the file declares. A fourth profile is a decision, not a drive-by edit.
func TestManifestDeclaresExactlyThreeProfiles(t *testing.T) {
	m := parseManifest(read(t, "install.manifest"))
	if got := strings.Join(m.profileIDs, ","); got != "minimal,web,go" {
		t.Fatalf("profiles = %q, want minimal,web,go", got)
	}
	for id, groups := range m.profiles {
		for _, g := range groups {
			if _, ok := m.platforms[g]; !ok {
				t.Errorf("profile %s names group %q the file does not declare", id, g)
			}
		}
	}
}

// `aval install --yes --profile NAME` installs exactly the profile's groups
// and nothing else, as the manifest text says.
func TestProfileYesInstallsExactlyTheProfileGroups(t *testing.T) {
	m := parseManifest(read(t, "install.manifest"))
	for _, id := range m.profileIDs {
		t.Run(id, func(t *testing.T) {
			want := m.destinations(t, m.profiles[id])
			got := dryRunDestinations(t, "install", "--yes", "--dry-run", "--profile", id, "--repo", repo)
			assertSameDestinations(t, want, got)
			isTrue(t, "the profile installs something", len(got) > 0)
		})
	}
}
