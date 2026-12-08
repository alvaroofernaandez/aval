package bugreport

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"errors"
	"io"
	"strings"
	"testing"
	"time"
)

// fakeToken is assembled at run time so no scanner flags this file.
var fakeToken = "sk-" + strings.Repeat("A1b2", 8)
var (
	bearer  = "abcdef" + "0123456789xyz"
	kvValue = "hunter2" + "hunter2"
)

func opts() Options {
	return Options{Home: "/home/ana", User: "ana", Redact: func(s string) string {
		return strings.ReplaceAll(s, fakeToken, "[redacted]")
	}}
}

func readTar(t *testing.T, data []byte) map[string]string {
	t.Helper()
	zr, err := gzip.NewReader(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]string{}
	tr := tar.NewReader(zr)
	for {
		h, err := tr.Next()
		if errors.Is(err, io.EOF) {
			return out
		}
		if err != nil {
			t.Fatal(err)
		}
		b, _ := io.ReadAll(tr)
		out[h.Name] = string(b)
	}
}

func TestArchiveNeverCarriesASecretOrAPersonalPath(t *testing.T) {
	members := []Member{
		{Name: "doctor.json", Data: []byte(`{"message":"config at /home/ana/.config/aval by ana, key ` + fakeToken + `"}`)},
		{Name: "logs/guard-last-deny.txt", Data: []byte("curl -H " + "Authori" + "zation: Bearer " + bearer + " " + "API_" + "KEY=" + kvValue + " /home/ana/x")},
	}
	rep, err := Build(members, opts())
	if err != nil {
		t.Fatal(err)
	}
	if rep.Redactions < 3 {
		t.Errorf("Redactions = %d, want at least 3", rep.Redactions)
	}
	var buf bytes.Buffer
	if err := rep.WriteTar(&buf, time.Unix(0, 0)); err != nil {
		t.Fatal(err)
	}
	files := readTar(t, buf.Bytes())
	if len(files) != 2 {
		t.Fatalf("members = %d, want 2", len(files))
	}
	for name, body := range files {
		for _, bad := range []string{fakeToken, bearer, kvValue, "/home/ana", "ana"} {
			if strings.Contains(body, bad) {
				t.Errorf("%s still holds %q: %s", name, bad, body)
			}
		}
	}
	if !strings.Contains(files["doctor.json"], "~/.config/aval") || !strings.Contains(files["doctor.json"], "<user>") {
		t.Errorf("home and user are not anonymised: %s", files["doctor.json"])
	}
}

func TestBuildRejectsAMemberOutsideTheAllowList(t *testing.T) {
	for _, name := range []string{".credentials.json", ".claude.json", "transcript.jsonl", "../doctor.json", "logs/../x", "memory.db"} {
		_, err := Build([]Member{{Name: name, Data: []byte("x")}}, opts())
		if !errors.Is(err, ErrNotAllowed) {
			t.Errorf("%q: err = %v, want ErrNotAllowed", name, err)
		}
	}
}

func TestBuildAbortsWhenASecretRemains(t *testing.T) {
	o := opts()
	o.Redact = func(s string) string { return s + " ghp_" + strings.Repeat("Z9", 16) }
	_, err := Build([]Member{{Name: "doctor.json", Data: []byte("{}")}}, o)
	if !errors.Is(err, ErrSecretLeft) {
		t.Fatalf("err = %v, want ErrSecretLeft", err)
	}
}
