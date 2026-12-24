package main

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"testing"
)

func TestInitPreservesExistingFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(path, []byte("user content"), 0600); err != nil {
		t.Fatal(err)
	}
	if run([]string{"init", "--output", path}, io.Discard, io.Discard) != 2 {
		t.Fatal("unexpected overwrite")
	}
	got, err := os.ReadFile(path)
	if err != nil || string(got) != "user content" {
		t.Fatal(string(got), err)
	}
	if run([]string{"init", "--output", path, "--force"}, io.Discard, io.Discard) != 0 {
		t.Fatal("force failed")
	}
}
func TestUsageCodes(t *testing.T) {
	for _, cmd := range []string{"init", "inspect", "diff", "check"} {
		var buf bytes.Buffer
		if run([]string{cmd, "-h"}, &buf, &buf) != 0 || buf.Len() == 0 {
			t.Error(cmd)
		}
	}
	if run([]string{"version", "extra"}, io.Discard, io.Discard) != 2 {
		t.Error("trailing argument")
	}
}
