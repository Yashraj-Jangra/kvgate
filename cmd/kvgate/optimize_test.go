package main

import (
	"bytes"
	"encoding/json"
	"github.com/Yashraj-Jangra/kvgate/internal/budget"
	"github.com/Yashraj-Jangra/kvgate/internal/optimize"
	"path/filepath"
	"testing"
)

func TestExportCandidate(t *testing.T) {
	var buf, stderr bytes.Buffer
	path := filepath.Join(t.TempDir(), "chosen.yaml")
	args := []string{"optimize", "--config", "../../examples/placement.yaml", "--gpus", "custom", "--export", path, "--contexts", "4096,8192", "--format", "json"}
	if code := run(args, &buf, &stderr); code != 0 {
		t.Fatal(code, stderr.String())
	}
	var s optimize.Search
	if err := json.Unmarshal(buf.Bytes(), &s); err != nil || len(s.Accepted) != 1 || len(s.Rejected) != 1 || s.Best == nil {
		t.Fatal(s, err)
	}
	buf.Reset()
	if code := run([]string{"check", "--config", path, "--format", "json"}, &buf, &stderr); code != 0 {
		t.Fatal(code, stderr.String())
	}
	var r budget.Result
	if err := json.Unmarshal(buf.Bytes(), &r); err != nil || !r.Passed || r.PeakVRAMGiB != s.Best.PeakVRAMGiB || r.MaxModelLen != s.Best.MaxModelLen || r.Prompt.Tokens != s.Best.Prompt.Tokens {
		t.Fatal(err, r)
	}
	if code := run(args, &buf, &stderr); code != 2 {
		t.Fatal("overwrote existing output")
	}
	if code := run([]string{"optimize", "--config", "../../examples/kvgate.yaml", "--weights", "int4"}, &buf, &stderr); code != 1 {
		t.Fatal("relaxed bf16", code)
	}
}
