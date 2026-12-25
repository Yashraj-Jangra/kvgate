package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSimulateCLI(t *testing.T) {
	var out, errs bytes.Buffer
	cmd := func(args ...string) int {
		out.Reset()
		errs.Reset()
		return run(append([]string{"simulate"}, args...), &out, &errs)
	}
	if cmd("--trace", "../../examples/trace.json", "--scenario", "../../examples/simulation.json") != 0 || !strings.Contains(out.String(), "4/4 completed") || !strings.Contains(out.String(), "needs measured") {
		t.Fatal(out.String(), errs.String())
	}
	if cmd("--format", "json") != 0 || !json.Valid(out.Bytes()) {
		t.Fatal(errs.String())
	}
	first := out.String()
	if cmd("--format", "json") != 0 || first != out.String() {
		t.Fatal("replay changed")
	}
	path := filepath.Join(t.TempDir(), "trace.json")
	if err := os.WriteFile(path, []byte(`[{"arrival":0,"prompt":8192,"output":1}]`), 0600); err != nil {
		t.Fatal(err)
	}
	if cmd("--trace", path) != 1 || !strings.Contains(out.String(), "FAIL") {
		t.Fatal(errs.String())
	}
	for _, args := range [][]string{{"--trace", path, "--seed", "1"}, {"--format", "invalid"}, {"--requests", "0"}, {"--trace", "not-found.json"}} {
		if cmd(args...) != 2 {
			t.Fatal(args)
		}
	}
}
