package main

import (
	"bytes"
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"
)

func TestOfflineReproducibleReports(t *testing.T) {
	// Two independent checkouts must yield identical reports.
	runAt := func(dir string) map[string]string {
		put := func(file string, b []byte) {
			if err := os.WriteFile(filepath.Join(dir, file), b, 0600); err != nil {
				t.Fatal(err)
			}
		}
		put("model.json", []byte(`{"num_hidden_layers":2,"hidden_size":16,"num_attention_heads":4}`))
		h := `{"scale":{"dtype":"F16","shape":[],"data_offsets":[0,2]}}`
		put("w.safetensors", append(append(binary.LittleEndian.AppendUint64(nil, uint64(len(h))), h...), 0, 0))
		put("p.txt", []byte("private text 名\r\n"))
		put("tools.json", []byte(`{"name":"private-tool"}`))
		cfg := `model_config: model.json
model_revision: fixture
checkpoint: w.safetensors
params_b: 1
max_model_len: 512
prompt_files: [p.txt]
tool_schemas: [tools.json]
gpu_count: 2
device_weight_fractions: [0.7, 0.3]
device_overhead_gb: [1, 0]
cpu_offload_gb: 0.25
cpu_budget_gb: 1
quant_group_size: 128
quant_scale_bytes: 2
weight_dtype: int4
max_vram_delta_pct: 0
`
		put("check.yaml", []byte(cfg))
		path := filepath.Join(dir, "check.yaml")
		reports := map[string]string{}
		for _, format := range []string{"json", "sarif", "markdown", "table"} {
			for _, args := range [][]string{{"check", "--config", path}, {"diff", "--head-config", path}} {
				var out, stderr bytes.Buffer
				code := run(append(args, "--format", format), &out, &stderr)
				if code != 0 || out.Len() == 0 || bytes.Contains(out.Bytes(), []byte("private")) || !bytes.Contains(out.Bytes(), []byte("2 bytes")) {
					t.Fatalf("%s %s: %d %s", args[0], format, code, stderr.String())
				}
				reports[args[0]+format] = out.String()
			}
		}
		put("p.txt", []byte{0xff})
		for _, side := range []string{"base", "head"} {
			var out, stderr bytes.Buffer
			args := []string{"diff", "--" + side + "-config", path, "--base-prompt", filepath.Join(dir, "tools.json"), "--head-prompt", filepath.Join(dir, "tools.json")}
			if side == "base" {
				args[4] = filepath.Join(dir, "p.txt")
			} else {
				args[6] = filepath.Join(dir, "p.txt")
			}
			if run(args, &out, &stderr) != 2 || out.Len() != 0 || !bytes.Contains(stderr.Bytes(), []byte(side+":")) {
				t.Error(side, stderr.String())
			}
		}
		return reports
	}
	first := runAt(t.TempDir())
	for k, v := range runAt(t.TempDir()) {
		if first[k] != v {
			t.Error("checkout-dependent report", k)
		}
	}
}
