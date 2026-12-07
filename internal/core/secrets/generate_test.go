package secrets

import (
	"strings"
	"testing"
)

func TestGenerateDrawsNCharactersOfTheAlphabet(t *testing.T) {
	a, err := Generate(24)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := Generate(24)
	if len(a) != 24 || strings.Trim(a, GenAlphabet) != "" {
		t.Errorf("len %d, only alphabet characters = %v; want 24, true", len(a), strings.Trim(a, GenAlphabet) == "")
	}
	if a == b {
		t.Error("two values are equal")
	}
}
