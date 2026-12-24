package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Yashraj-Jangra/kvgate/internal/version"
)

func TestVersionMatchesSARIF(t *testing.T) {
	var out bytes.Buffer
	if run([]string{"version"}, &out, &out) != 0 || out.String() != "kvgate v"+version.Current+"\n" {
		t.Fatalf("unexpected version %q", out.String())
	}
	out.Reset()
	if run([]string{"check", "--config", "../../examples/kvgate.yaml", "--format", "sarif"}, &out, &out) != 0 {
		t.Fatal(out.String())
	}
	var log struct {
		Runs []struct {
			Tool struct{ Driver struct{ Version string } }
		}
	}
	if err := json.Unmarshal(out.Bytes(), &log); err != nil || len(log.Runs) != 1 || log.Runs[0].Tool.Driver.Version != version.Current {
		t.Fatalf("expected SARIF driver version %s, got %s", version.Current, out.String())
	}
}

func TestWebOrigins(t *testing.T) {
	for raw, want := range map[string]string{
		"https://Planner.Example:443/": "https://planner.example",
		"http://127.0.0.1:9000":        "http://127.0.0.1:9000",
		"http://[::1]:80/":             "http://[::1]",
	} {
		got, err := webOrigin(raw)
		if err != nil || got.String() != want {
			t.Errorf("origin %q: got %v, %v", raw, got, err)
		}
	}
	for _, raw := range []string{"*", "https://*.example", "ftp://example", "example:80", "https://user@example", "https://example/a", "https://example?query", "https://example/#fragment", "http://example:65536", "http://example:0"} {
		if _, err := webOrigin(raw); err == nil {
			t.Errorf("accepted invalid origin %q", raw)
		}
	}
	t.Setenv("KVGATE_ORIGIN", "https://bad.example/path")
	for _, args := range [][]string{{"web"}, {"web", "--bind", "bad"}, {"web", "--port", "-1"}, {"tui", "--origin", "https://example"}} {
		var output bytes.Buffer
		if code := run(args, &output, &output); code != exitError {
			t.Errorf("%v: exit %d, %s", args, code, output.String())
		}
	}
}

func TestPlannerInputs(t *testing.T) {
	model := filepath.Join("..", "..", "testdata", "gemma3-4b.json")
	for _, tc := range []struct {
		args []string
		code int
		want string
	}{
		{[]string{"--model-config", model}, 2, "params_b"},
		{[]string{"--model-config", model, "--params-b", "4.3"}, 0, "Windowed 29"},
		{[]string{"--model-config", model, "--config", "sample.yaml"}, 2, "either"},
		{[]string{"--params-b", "3"}, 2, "requires"},
	} {
		var output bytes.Buffer
		code := runPlanner("tui", tc.args, strings.NewReader("q\n"), &output, &output)
		if code != tc.code || !strings.Contains(output.String(), tc.want) {
			t.Errorf("%v: exit %d, %s", tc.args, code, output.String())
		}
	}
	var out bytes.Buffer
	if code := run([]string{"list", "--format", "json"}, &out, &out); code != 0 || !json.Valid(out.Bytes()) || !strings.Contains(out.String(), "mi300x-192gb") {
		t.Errorf("list: %s", out.String())
	}
}

func TestInitAndCheckExitCodes(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "kvgate.yaml")

	var out, errBuf bytes.Buffer
	if code := run([]string{"init", "--output", cfgPath}, &out, &errBuf); code != exitPass {
		t.Fatalf("init exit = %d, want 0 (stderr=%s)", code, errBuf.String())
	}
	// Second init without --force must exit 2.
	out.Reset()
	errBuf.Reset()
	if code := run([]string{"init", "--output", cfgPath}, &out, &errBuf); code != exitError {
		t.Fatalf("duplicate init exit = %d, want 2", code)
	}

	// Pass check against example config.
	out.Reset()
	errBuf.Reset()
	exampleCfg := filepath.Join("..", "..", "examples", "kvgate.yaml")
	if code := run([]string{"check", "--config", exampleCfg, "--format", "table"}, &out, &errBuf); code != exitPass {
		t.Fatalf("example check exit = %d, want 0 (stderr=%s)", code, errBuf.String())
	}
	if !strings.Contains(out.String(), "kvgate check: PASS") {
		t.Errorf("unexpected stdout:\n%s", out.String())
	}

	// Invalid config must exit 2.
	badCfg := filepath.Join(dir, "bad.yaml")
	if err := os.WriteFile(badCfg, []byte("unknown_field: 123\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	errBuf.Reset()
	if code := run([]string{"check", "--config", badCfg}, &out, &errBuf); code != exitError {
		t.Fatalf("bad config exit = %d, want 2", code)
	}

	// Overflow config must exit 1 and produce valid SARIF.
	overCfg := filepath.Join(dir, "over.yaml")
	modelPath, err := filepath.Abs(filepath.Join("..", "..", "testdata", "llama2-7b-mha.json"))
	if err != nil {
		t.Fatal(err)
	}
	content := "gpu: l4-24gb\nmodel_config: " + filepath.ToSlash(modelPath) + "\nweight_dtype: bf16\nkv_dtype: bf16\nmax_model_len: 4096\nconcurrency: 16\n"
	if err := os.WriteFile(overCfg, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	errBuf.Reset()
	if code := run([]string{"check", "--config", overCfg, "--format", "sarif"}, &out, &errBuf); code != exitFail {
		t.Fatalf("overflow check exit = %d, want 1 (stderr=%s)", code, errBuf.String())
	}
	var sarif map[string]any
	if err := json.Unmarshal(out.Bytes(), &sarif); err != nil {
		t.Fatalf("invalid SARIF JSON: %v\n%s", err, out.String())
	}
	if sarif["version"] != "2.1.0" {
		t.Errorf("sarif version = %v, want 2.1.0", sarif["version"])
	}
}

func TestDiffExitCodes(t *testing.T) {
	dir := t.TempDir()
	llama3, err := filepath.Abs(filepath.Join("..", "..", "testdata", "llama3-8b.json"))
	if err != nil {
		t.Fatal(err)
	}
	llama2MHA, err := filepath.Abs(filepath.Join("..", "..", "testdata", "llama2-7b-mha.json"))
	if err != nil {
		t.Fatal(err)
	}
	basePrompt, err := filepath.Abs(filepath.Join("..", "..", "testdata", "system-prompt-base.txt"))
	if err != nil {
		t.Fatal(err)
	}
	headPrompt, err := filepath.Abs(filepath.Join("..", "..", "testdata", "system-prompt-head.txt"))
	if err != nil {
		t.Fatal(err)
	}

	baseCfg := filepath.Join(dir, "base.yaml")
	content := "gpu: h100-80gb\nmodel_config: " + filepath.ToSlash(llama3) + "\nweight_dtype: bf16\nkv_dtype: bf16\nmax_model_len: 8192\nconcurrency: 16\nmax_vram_delta_pct: 5\n"
	if err := os.WriteFile(baseCfg, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}

	// Missing config flags must exit 2.
	var out, errBuf bytes.Buffer
	if code := run([]string{"diff"}, &out, &errBuf); code != exitError {
		t.Fatalf("diff without configs exit = %d, want 2", code)
	}

	// Prompt-only diff within max_model_len passes exit 0.
	out.Reset()
	errBuf.Reset()
	if code := run([]string{
		"diff",
		"--base-config", baseCfg,
		"--base-prompt", basePrompt,
		"--head-prompt", headPrompt,
		"--format", "markdown",
	}, &out, &errBuf); code != exitPass {
		t.Fatalf("prompt diff exit = %d, want 0 (stderr=%s)", code, errBuf.String())
	}
	if !strings.Contains(out.String(), "### kvgate diff: PASS") {
		t.Errorf("unexpected markdown:\n%s", out.String())
	}

	// Model swap from GQA (llama3-8b) to MHA (llama2-7b-mha) blows up KV cache -> exit 1.
	out.Reset()
	errBuf.Reset()
	if code := run([]string{
		"diff",
		"--base-config", baseCfg,
		"--head-model", llama2MHA,
		"--format", "table",
	}, &out, &errBuf); code != exitFail {
		t.Fatalf("model swap regression exit = %d, want 1 (stderr=%s)", code, errBuf.String())
	}
	if !strings.Contains(out.String(), "kvgate diff: FAIL") || !strings.Contains(out.String(), "KVG006") {
		t.Errorf("unexpected diff output:\n%s", out.String())
	}
}
