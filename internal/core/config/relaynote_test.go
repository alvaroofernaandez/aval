package config

import "testing"

func TestRelayNote_OptInOffByDefault(t *testing.T) {
	f, _, err := Load(write(t, ""))
	if err != nil {
		t.Fatal(err)
	}
	if v, _ := f.Resolve("relay.note", nil, func(string) string { return "" }); v != "off" {
		t.Errorf("relay.note default = %q, want off", v)
	}
	if !Known("relay.note") {
		t.Error("relay.note is not a known key")
	}
	p := write(t, "")
	if err := Set(p, "relay.note", "on"); err != nil {
		t.Fatalf("Set relay.note on: %v", err)
	}
	if err := Set(p, "relay.note", "maybe"); err == nil {
		t.Error("Set relay.note maybe: want an error")
	}
	f, _, _ = Load(p)
	if v, ok := f.Get("relay.note"); !ok || v != "on" {
		t.Errorf("relay.note = %q, %v; want on", v, ok)
	}
}
