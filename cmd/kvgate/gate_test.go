package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestMultiGate(t *testing.T) {
	dir := t.TempDir()
	path := func(n string) string { return filepath.Join(dir, n) }
	snapshot := path("snapshot.json")
	var b bytes.Buffer
	check := func(want int, args ...string) {
		t.Helper()
		b.Reset()
		got := run(append([]string{"gate", "--targets", "../../examples/targets.json"}, args...), &b, &b)
		if got != want {
			t.Fatalf("want %d got %d %.180s", want, got, b.String())
		}
	}
	check(0, "--policy", "../../examples/policy.json", "--snapshot", snapshot, "--format", "json")
	var g gateReport
	if e := json.Unmarshal(b.Bytes(), &g); e != nil || len(g.Targets) != 2 || !g.Passed {
		t.Fatal("batch", e)
	}
	check(0, "--baseline", snapshot, "--format", "markdown")
	check(2, "--snapshot", snapshot)
	put := func(name, body string) string {
		if e := os.WriteFile(path(name), []byte(body), 0600); e != nil {
			t.Fatal(e)
		}
		return path(name)
	}
	strict := put("strict", `{"max_vram_delta_pct":1}`)
	check(2, "--policy", strict)
	old := put("old", `{"schema":1,"peaks_gib":{"chat":30,"serving":20}}`)
	check(1, "--baseline", old, "--policy", strict, "--format", "json")
	if !strings.Contains(b.String(), "KVG006") {
		t.Fatal("drift")
	}
	check(1, "--baseline", old, "--policy", strict, "--format", "sarif")
	if !json.Valid(b.Bytes()) || !strings.Contains(b.String(), "physicalLocation") {
		t.Fatal("missing SARIF location")
	}
	check(2, "--policy", put("missing", `{"required_targets":["new"]}`))
	check(1, "--policy", put("cap", `{"max_vram_pct":10}`))
	check(2, "--policy", put("bad", `{"max_vram_pct":101}`))
	check(2, "--baseline", put("empty", `{"schema":1,"peaks_gib":{}}`))
}
