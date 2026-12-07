package run

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func realPlan(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("..", "..", "..", "odd", "tasks", name))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestItemsOfGoNativeT4(t *testing.T) {
	items := Items(realPlan(t, "go-native.md"))
	it, err := Pick(items, "T4")
	if err != nil {
		t.Fatal(err)
	}
	want := "Claude hooks (`config/claude/hooks/*.sh`) → `aval hook <name>`; settings.json points at the binary."
	if it.ID != "T4" || !it.Done || it.Text != want {
		t.Fatalf("T4 = %+v, want done with text %q", it, want)
	}
	if len(items) != 8 {
		t.Fatalf("go-native has %d items, want 8", len(items))
	}
}

func TestItemsFormats(t *testing.T) {
	src := "# x\n\n- [ ] T1 first\n      continued here\n  and here\n- [x] **T2 bold**: second\n- [ ] not an item\n- [ ] T3 third\n\nprose\n"
	got := Items(src)
	want := []Item{{"T1", false, "first continued here and here"}, {"T2", true, "bold: second"}, {"T3", false, "third"}}
	if len(got) != len(want) {
		t.Fatalf("items = %+v, want %+v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("item %d = %+v, want %+v", i, got[i], want[i])
		}
	}
}

func TestPick(t *testing.T) {
	items := []Item{{"T1", true, "a"}, {"T2", false, "b"}, {"T3", false, "c"}}
	if it, err := Pick(items, ""); err != nil || it.ID != "T2" {
		t.Fatalf("first unchecked = %+v, %v", it, err)
	}
	if _, err := Pick(items, "T9"); !errors.Is(err, ErrNoItem) {
		t.Fatalf("T9: err = %v, want ErrNoItem", err)
	}
	if _, err := Pick(items[:1], ""); !errors.Is(err, ErrNoOpenItem) {
		t.Fatalf("all done: err = %v, want ErrNoOpenItem", err)
	}
}

func TestEveryRealPlanParses(t *testing.T) {
	files, err := filepath.Glob(filepath.Join("..", "..", "..", "odd", "tasks", "*.md"))
	if err != nil || len(files) == 0 {
		t.Fatalf("no plans: %v", err)
	}
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		seen := map[string]bool{}
		for _, it := range Items(string(b)) {
			if it.Text == "" || seen[it.ID] {
				t.Errorf("%s: item %+v is empty or repeated", filepath.Base(f), it)
			}
			seen[it.ID] = true
		}
	}
}
