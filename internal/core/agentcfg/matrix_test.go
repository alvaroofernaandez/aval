package agentcfg_test

import (
	"strings"
	"testing"

	"github.com/alvaroofernaandez/aval/internal/core/agentcfg"
)

// stub declares support and renders nothing: the matrix never renders.
type stub struct {
	name string
	caps agentcfg.Capabilities
}

func (s stub) Name() string                                            { return s.name }
func (s stub) Capabilities() agentcfg.Capabilities                     { return s.caps }
func (stub) Render(agentcfg.Config) (agentcfg.Rendered, error)         { return agentcfg.Rendered{}, nil }
func (stub) Diff(string, agentcfg.Rendered) ([]agentcfg.Change, error) { return nil, nil }
func (stub) Apply(string, agentcfg.Rendered, agentcfg.ApplyOptions) ([]agentcfg.Change, error) {
	return nil, nil
}

type documented struct{ stub }

func (documented) Doc() agentcfg.Doc {
	return agentcfg.Doc{Checked: "by hand", Notes: map[agentcfg.Capability]string{agentcfg.CapHooks: "plugins only"}}
}

func matrixAdapters() []agentcfg.Adapter {
	b := stub{"b-rt", agentcfg.Capabilities{agentcfg.CapRules: agentcfg.Full, agentcfg.CapHooks: agentcfg.Partial}}
	a := stub{"a-rt", agentcfg.Capabilities{agentcfg.CapRules: agentcfg.Full}}
	return []agentcfg.Adapter{b, documented{a}}
}

func TestMatrixTableIsSortedAndComplete(t *testing.T) {
	got := agentcfg.Matrix(matrixAdapters()).Table()
	want := "adapter  rules        skills       commands     agents       hooks        permissions  mcp\n" +
		"a-rt     full         unsupported  unsupported  unsupported  unsupported  unsupported  unsupported\n" +
		"b-rt     full         unsupported  unsupported  unsupported  partial      unsupported  unsupported\n"
	if got != want {
		t.Errorf("table =\n%q\nwant\n%q", got, want)
	}
}

func TestMatrixJSONIsStableAndCarriesTheDoc(t *testing.T) {
	a, err := agentcfg.Matrix(matrixAdapters()).JSON()
	if err != nil {
		t.Fatal(err)
	}
	b, _ := agentcfg.Matrix(matrixAdapters()).JSON()
	if string(a) != string(b) {
		t.Error("two runs differ")
	}
	s := string(a)
	for _, w := range []string{`"adapter": "a-rt"`, `"checked": "by hand"`, `"hooks": "plugins only"`, `"checked": "undocumented"`} {
		if !strings.Contains(s, w) {
			t.Errorf("JSON misses %s:\n%s", w, s)
		}
	}
	if strings.Index(s, "a-rt") > strings.Index(s, "b-rt") {
		t.Error("rows are not sorted by adapter")
	}
}
