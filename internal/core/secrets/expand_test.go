package secrets

import (
	"errors"
	"slices"
	"testing"
)

func TestExpandArgsReplacesEverySubstring(t *testing.T) {
	s := NewMemory()
	_ = s.Set("a.token", "T1")
	_ = s.Set("b", "B2")
	in := []string{"-y", "--token={{secret:a.token}}", "{{secret:b}}", "x{{secret:b}}-{{secret:a.token}}y", "plain"}
	got, err := ExpandArgs(s, in)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"-y", "--token=T1", "B2", "xB2-T1y", "plain"}
	if !slices.Equal(got, want) {
		t.Errorf("ExpandArgs = %v, want %v", got, want)
	}
	if in[1] != "--token={{secret:a.token}}" {
		t.Error("the input argv was modified")
	}
}

func TestExpandArgsUnknownNameIsAnError(t *testing.T) {
	s := NewMemory()
	_ = s.Set("known", "SENTINEL")
	got, err := ExpandArgs(s, []string{"{{secret:known}}", "--k={{secret:nope}}"})
	if !errors.Is(err, ErrNotFound) || got != nil {
		t.Fatalf("got %v, %v; want nil and ErrNotFound", got, err)
	}
	if _, err := ExpandArgs(s, []string{"{{secret:-bad}}"}); !errors.Is(err, ErrInvalidName) {
		t.Errorf("invalid name: err = %v, want ErrInvalidName", err)
	}
}
