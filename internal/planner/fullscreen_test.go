package planner

import (
	"archive/zip"
	"bytes"
	"path/filepath"
	"strings"
	"testing"
)

func TestFullscreenFallbackAndExport(t *testing.T) {
	s, err := New("")
	if err != nil {
		t.Fatal(err)
	}
	var b bytes.Buffer
	ok, err := s.Fullscreen(strings.NewReader("q\n"), &b, true)
	if err != nil || !ok || strings.Contains(b.String(), "\033") || !strings.Contains(b.String(), "33.46") {
		t.Fatalf("fallback %v %s", err, b.String())
	}
	dir := t.TempDir()
	u, err := newScreen(s)
	if err != nil {
		t.Fatal(err)
	}
	if msg := u.export(dir); !strings.HasPrefix(msg, "Saved") {
		t.Fatal(msg)
	}
	if msg := u.export(dir); !strings.Contains(msg, "exists") {
		t.Fatal(msg)
	}
	z, err := zip.OpenReader(filepath.Join(dir, "kvgate.zip"))
	if err != nil {
		t.Fatal(err)
	}
	defer z.Close()
	if _, err := z.Open("check.csv"); err != nil {
		t.Fatal(err)
	}
}
