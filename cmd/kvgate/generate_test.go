package main

import (
	"bytes"
	"gopkg.in/yaml.v3"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestGenerateStaticMappings(t *testing.T) {
	dir := t.TempDir()
	config := filepath.Join(dir, "plan.yaml")
	m, err := filepath.Abs("../../testdata/llama3-8b.json")
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(config, []byte("model_config: "+filepath.ToSlash(m)+"\nmax_model_len: 2048\nweight_dtype: fp16\nkv_dtype: fp16\nconcurrency: 2\noutput_tokens: 256\n"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, target := range []string{"compose", "ollama", "vllm"} {
		args := []string{"generate", "--config", config, "--target", target, "--model", "owner/example"}
		var out, stderr bytes.Buffer
		if run(args, &out, &stderr) != 0 {
			t.Fatal(stderr.String())
		}
		if target == "ollama" {
			if !strings.Contains(out.String(), "FROM owner/example\nPARAMETER num_ctx 2048\nPARAMETER num_predict 256\n") {
				t.Error(out.String())
			}
		} else {
			var doc map[string]any
			if err = yaml.Unmarshal(out.Bytes(), &doc); err != nil {
				t.Fatal(err)
			}
			if target == "vllm" && (doc["max-model-len"] != 2048 || doc["max-num-seqs"] != 2 || doc["gpu-memory-utilization"] != .9) {
				t.Error(doc)
			}
			if target == "compose" && (!strings.Contains(out.String(), "127.0.0.1:8000:8000") || !strings.Contains(out.String(), "vllm/vllm-openai:v0.10.0")) {
				t.Error(doc)
			}
		}
		file := filepath.Join(dir, target)
		if err = os.WriteFile(file, out.Bytes(), 0600); err != nil {
			t.Fatal(err)
		}
		verify := append(args, "--validate", file)
		if run(verify, &out, &stderr) != 0 {
			t.Fatal(stderr.String())
		}
		if err = os.WriteFile(file, []byte("changed"), 0600); err != nil {
			t.Fatal(err)
		}
		if run(verify, &out, &stderr) != 2 {
			t.Error("accepted drift")
		}
		args[len(args)-1] = "bad\nFROM injection"
		if run(args, &out, &stderr) != 2 {
			t.Error("accepted multiline model")
		}
	}
}
