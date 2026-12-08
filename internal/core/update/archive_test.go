package update

import (
	"archive/zip"
	"bytes"
	"errors"
	"testing"
)

func TestExtractBinaryFromAWindowsZip(t *testing.T) {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	w, _ := zw.Create("aval.exe")
	_, _ = w.Write([]byte("exe-bytes"))
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	got, err := extractBinary(buf.Bytes(), "windows")
	if err != nil || string(got) != "exe-bytes" {
		t.Fatalf("extract = %q, %v", got, err)
	}
	if _, err := extractBinary(tarGz(t, "aval", []byte("x")), "windows"); !errors.Is(err, ErrArchive) {
		t.Fatalf("a tar.gz as a windows archive: err = %v, want ErrArchive", err)
	}
}
