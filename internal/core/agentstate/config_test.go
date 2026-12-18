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

func TestFormatRoundTripsThroughParseConfig(t *testing.T) {
	cases := []struct {
		name                            string
		sound                           bool
		blocked, done, dndStart, dndEnd string
	}{
		{"defaults", false, "Ping", "Glass", "", ""},
		{"sound on, custom names", true, "Hero", "my_sound-2.v1", "", ""},
		{"quiet hours", true, "Ping", "Glass", "09:00", "17:30"},
		{"quiet past midnight", false, "Ping", "Glass", "22:00", "08:00"},
	}
	for _, tc := range cases {
		c, err := NewConfig(tc.sound, tc.blocked, tc.done, tc.dndStart, tc.dndEnd)
		if err != nil {
			t.Fatalf("%s: NewConfig: %v", tc.name, err)
		}
		back, err := ParseConfig(strings.NewReader(string(Format(c))))
		if err != nil {
			t.Fatalf("%s: ParseConfig(Format): %v\n%s", tc.name, err, Format(c))
		}
		if back != c {
			t.Errorf("%s: round trip = %+v, want %+v", tc.name, back, c)
		}
		start, end, ok := back.DND()
		if ok != (tc.dndStart != "") || start != tc.dndStart || end != tc.dndEnd {
			t.Errorf("%s: DND() = %q %q %v, want %q %q", tc.name, start, end, ok, tc.dndStart, tc.dndEnd)
		}
	}
}

func TestNewConfigNamesTheInvalidKey(t *testing.T) {
	cases := []struct {
		key                             string
		blocked, done, dndStart, dndEnd string
	}{
		{"sound.blocked", "../x", "Glass", "", ""},
		{"sound.done", "Ping", "-rf", "", ""},
		{"dnd.start", "Ping", "Glass", "25:00", "08:00"},
		{"dnd.end", "Ping", "Glass", "22:00", ""},
		{"dnd.start", "Ping", "Glass", "", "08:00"},
	}
	for _, tc := range cases {
		_, err := NewConfig(true, tc.blocked, tc.done, tc.dndStart, tc.dndEnd)
		var ke *KeyError
		if !errors.As(err, &ke) || ke.Key != tc.key {
			t.Errorf("NewConfig(%q, %q, %q, %q) = %v, want a *KeyError for %s", tc.blocked, tc.done, tc.dndStart, tc.dndEnd, err, tc.key)
		}
	}
}
