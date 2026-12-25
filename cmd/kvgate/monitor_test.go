package main

import (
	"bytes"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
)

func TestMonitorFiles(t *testing.T) {
	var b bytes.Buffer
	runArgs := func(args ...string) int { b.Reset(); return run(append([]string{"monitor"}, args...), &b, &b) }
	path := filepath.Join(t.TempDir(), "normalized.json")
	if runArgs("--snapshot", "../../examples/staging.prom", "--output", path) != 0 || !strings.Contains(b.String(), "32  62.5") {
		t.Fatal(b.String())
	}
	if !strings.Contains(b.String(), "Samples 1 /") || strings.Contains(b.String(), " /  / ") {
		t.Fatal(b.String())
	}
	if runArgs("--input", path, "--format", "json") != 0 || !json.Valid(b.Bytes()) {
		t.Fatal(b.String())
	}
	if runArgs("--input", "../../examples/staging.json") != 0 || !strings.Contains(b.String(), "0.25  100  false") || !strings.Contains(b.String(), "Workload short-turns") {
		t.Fatal(b.String())
	}
	if runArgs("--input", path, "--output", path) != 2 || runArgs() != 2 {
		t.Fatal("source or overwrite")
	}
}
