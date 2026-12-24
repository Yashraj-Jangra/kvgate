package config

import (
	"path/filepath"
	"testing"
)

func TestParseStarterYAML(t *testing.T) {
	cfg, err := Parse([]byte(StarterYAML()), t.TempDir())
	if err != nil {
		t.Fatalf("StarterYAML should be valid: %v", err)
	}
	if cfg.GPU != DefaultGPU || cfg.GPUCount != 1 || cfg.BlockSize != 16 {
		t.Errorf("unexpected defaults: %+v", cfg)
	}
	if cfg.OverheadGB == nil || *cfg.OverheadGB != DefaultOverheadGiB {
		t.Errorf("unexpected overhead_gb: %v", cfg.OverheadGB)
	}
}

func TestParseErrors(t *testing.T) {
	cases := []struct {
		name string
		yaml string
	}{
		{"unknown field", "gpu: h100-80gb\nbogus_key: 1\n"},
		{"zero concurrency", "concurrency: 0"},
		{"zero block", "block_size: 0"},
		{"zero GPUs", "gpu_count: 0"},
		{"NaN", "vram_gb: .nan"},
		{"infinite threshold", "max_vram_delta_pct: .inf"},
		{"extra document", "gpu_count: 1\n---\nvram_gb: 1"},
		{"bad vram_gb", "vram_gb: -10\n"},
		{"bad gpu_count", "gpu_count: -1\n"},
		{"bad block_size", "block_size: -4\n"},
		{"bad overhead_pct", "overhead_pct: 99\n"},
		{"bad max_vram_pct", "max_vram_pct: 105\n"},
		{"bad max_vram_delta_pct", "max_vram_delta_pct: -2\n"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := Parse([]byte(tc.yaml), ""); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}
}

func TestLoadExampleConfig(t *testing.T) {
	cfg, err := LoadFile(filepath.Join("..", "..", "examples", "kvgate.yaml"))
	if err != nil {
		t.Fatalf("LoadFile examples/kvgate.yaml: %v", err)
	}
	if !filepath.IsAbs(cfg.ResolvedModelPath()) {
		t.Errorf("expected resolved model path to be absolute, got %q", cfg.ResolvedModelPath())
	}
	if !filepath.IsAbs(cfg.ResolvedPromptPath()) {
		t.Errorf("expected resolved prompt path to be absolute, got %q", cfg.ResolvedPromptPath())
	}
}
