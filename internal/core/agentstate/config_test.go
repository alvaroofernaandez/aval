package agentstate

import (
	"errors"
	"strings"
	"testing"
	"time"
)

func TestParseConfigDefaultsPlayNoSound(t *testing.T) {
	c, err := ParseConfig(strings.NewReader("# nothing set\n"))
	if err != nil {
		t.Fatal(err)
	}
	if want := DefaultConfig(); c != want {
		t.Errorf("config = %+v, want %+v", c, want)
	}
	if c.Sound {
		t.Error("sound is on by default")
	}
}

func TestParseConfigReadsEveryKey(t *testing.T) {
	c, err := ParseConfig(strings.NewReader(`
[sound]
enabled = true
blocked = "Basso"   # permission
done = "Hero"

[dnd]
start = "22:30"
end = "07:00"
`))
	if err != nil {
		t.Fatal(err)
	}
	if !c.Sound || c.BlockedSound != "Basso" || c.DoneSound != "Hero" {
		t.Errorf("sound = %+v", c)
	}
	at := func(h, m int) time.Time { return time.Date(2026, 12, 7, h, m, 0, 0, time.UTC) }
	for _, tc := range []struct {
		when time.Time
		want bool
	}{{at(23, 0), true}, {at(2, 0), true}, {at(22, 30), true}, {at(7, 0), false}, {at(12, 0), false}} {
		if got := c.Quiet(tc.when); got != tc.want {
			t.Errorf("Quiet(%s) = %v, want %v", tc.when.Format("15:04"), got, tc.want)
		}
	}
}

func TestParseConfigNamesTheInvalidKey(t *testing.T) {
	for _, tc := range []struct{ name, in, key string }{
		{"unknown key", "[sound]\nvolume = 3\n", "sound.volume"},
		{"unknown section", "[loud]\nx = 1\n", "loud.x"},
		{"bool expected", "[sound]\nenabled = \"yes\"\n", "sound.enabled"},
		{"bad sound name", "[sound]\nblocked = \"../../etc/x\"\n", "sound.blocked"},
		{"bad time", "[dnd]\nstart = \"25:00\"\nend = \"07:00\"\n", "dnd.start"},
		{"half a window", "[dnd]\nstart = \"22:00\"\n", "dnd.end"},
		{"key outside a table", "enabled = true\n", "enabled"},
		{"not a pair", "[sound]\nnonsense\n", "sound"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := ParseConfig(strings.NewReader(tc.in))
			var ke *KeyError
			if !errors.As(err, &ke) || ke.Key != tc.key {
				t.Errorf("err = %v, want a *KeyError for %q", err, tc.key)
			}
		})
	}
}
