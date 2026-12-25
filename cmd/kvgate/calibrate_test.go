package main

import (
	"bytes"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
)

func TestCalibrateCLI(t *testing.T) {
	var b bytes.Buffer
	train := "../../examples/staging.json"
	held := "../../examples/holdout.json"
	call := func(args ...string) int {
		b.Reset()
		return run(append([]string{"calibrate", "--as-of", "2026-12-10T00:00:00Z"}, args...), &b, &b)
	}
	path := filepath.Join(t.TempDir(), "profile.json")
	if call("--input", train, "--save", path, "--holdout", held) != 0 || !strings.Contains(b.String(), "MAE 2.0000 -> 0.5000 GiB") {
		t.Fatal(b.String())
	}
	if call("--input", held, "--profile", path, "--format", "json") != 0 || !json.Valid(b.Bytes()) {
		t.Fatal(b.String())
	}
	if call("--input", train, "--save", path) != 2 || call("--input", train, "--holdout", train) != 2 {
		t.Fatal(b.String())
	}
	if call("--input", train, "--config", "../../examples/kvgate.yaml") != 0 || !strings.Contains(b.String(), "33.4575 GiB") {
		t.Fatal(b.String())
	}
}
