package tests

import (
	"os"
	"regexp"
	"strings"
	"testing"
)

// docs/contract.md names the fixtures that guard each part of the public
// contract. A fixture the page names must exist, and the page must not claim a
// 1.0.0 freeze (the owner decision of #146: defined and guarded from the next
// release, no 1.0.0 cut).
func TestContractDocNamesRealFixturesAndNoFreeze(t *testing.T) {
	doc := read(t, "docs/contract.md")
	for _, section := range []string{"## Config", "## Command line", "## Hooks", "## Generations", "## Deprecation policy", "## Not part of the contract"} {
		mustContain(t, doc, section, "contract section")
	}
	paths := regexp.MustCompile("`((?:internal|cmd|tests)/[A-Za-z0-9_./-]*testdata/[A-Za-z0-9_./-]+)`").FindAllStringSubmatch(doc, -1)
	if len(paths) < 3 {
		t.Fatalf("contract.md names %d fixtures, want the config, hook and generation ones", len(paths))
	}
	for _, m := range paths {
		if _, err := os.Stat(p(m[1])); err != nil {
			t.Errorf("contract.md names %s: %v", m[1], err)
		}
	}
	for _, bad := range []string{"1.0.0 freeze", "frozen at 1.0", "v1.0.0 freeze"} {
		if strings.Contains(doc, bad) {
			t.Errorf("contract.md claims %q", bad)
		}
	}
}
