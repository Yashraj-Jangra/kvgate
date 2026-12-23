package model

import (
	"math"
	"path/filepath"
	"testing"
)

func TestLoadFixtures(t *testing.T) {
	tests := []struct {
		file          string
		wantAttn      AttentionType
		wantKVHeads   int
		wantHeadDim   int
		wantKVElems   int64
		wantSliding   int
		wantMoE       bool
	}{
		{
			file:        "llama3-8b.json",
			wantAttn:    AttentionGQA,
			wantKVHeads: 8,
			wantHeadDim: 128,
			// 32 layers * 8 kv heads * (128 + 128) = 65536
			wantKVElems: 65536,
		},
		{
			file:        "qwen2.5-7b.json",
			wantAttn:    AttentionGQA,
			wantKVHeads: 4,
			wantHeadDim: 128,
			// 28 layers * 4 kv heads * (128 + 128) = 28672; use_sliding_window=false
			wantKVElems: 28672,
			wantSliding: 0,
		},
		{
			file:        "falcon-7b-mqa.json",
			wantAttn:    AttentionMQA,
			wantKVHeads: 1,
			wantHeadDim: 64,
			// 32 layers * 1 kv head * (64 + 64) = 4096
			wantKVElems: 4096,
		},
		{
			file:        "llama2-7b-mha.json",
			wantAttn:    AttentionMHA,
			wantKVHeads: 32,
			wantHeadDim: 128,
			// 32 layers * 32 kv heads * (128 + 128) = 262144
			wantKVElems: 262144,
		},
		{
			file:        "deepseek-v3-mla.json",
			wantAttn:    AttentionMLA,
			wantKVHeads: 128,
			wantHeadDim: 192,
			// 61 layers * (kv_lora_rank=512 + qk_rope_head_dim=64) = 35136
			wantKVElems: 61 * 576,
			wantMoE:     true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.file, func(t *testing.T) {
			path := filepath.Join("..", "..", "testdata", tc.file)
			spec, err := LoadFile(path)
			if err != nil {
				t.Fatalf("LoadFile(%s) failed: %v", tc.file, err)
			}
			if spec.AttentionType != tc.wantAttn {
				t.Errorf("AttentionType = %q, want %q", spec.AttentionType, tc.wantAttn)
			}
			if spec.NumKeyValueHeads != tc.wantKVHeads {
				t.Errorf("NumKeyValueHeads = %d, want %d", spec.NumKeyValueHeads, tc.wantKVHeads)
			}
			if spec.HeadDim != tc.wantHeadDim {
				t.Errorf("HeadDim = %d, want %d", spec.HeadDim, tc.wantHeadDim)
			}
			if got := spec.KVElementsPerToken(); got != tc.wantKVElems {
				t.Errorf("KVElementsPerToken() = %d, want %d", got, tc.wantKVElems)
			}
			if spec.SlidingWindow != tc.wantSliding {
				t.Errorf("SlidingWindow = %d, want %d", spec.SlidingWindow, tc.wantSliding)
			}
			if spec.IsMoE != tc.wantMoE {
				t.Errorf("IsMoE = %v, want %v", spec.IsMoE, tc.wantMoE)
			}
		})
	}
}

func TestEstimateParamsBillions(t *testing.T) {
	llama3, err := LoadFile(filepath.Join("..", "..", "testdata", "llama3-8b.json"))
	if err != nil {
		t.Fatalf("load llama3-8b: %v", err)
	}
	paramsB, ok, _ := llama3.EstimateParamsBillions()
	if !ok {
		t.Fatalf("expected ok=true for llama3-8b")
	}
	if math.Abs(paramsB-8.03) > 0.1 {
		t.Errorf("llama3-8b estimated params = %.3fB, want ~8.03B", paramsB)
	}

	ds, err := LoadFile(filepath.Join("..", "..", "testdata", "deepseek-v3-mla.json"))
	if err != nil {
		t.Fatalf("load deepseek-v3: %v", err)
	}
	if _, ok, note := ds.EstimateParamsBillions(); ok || note == "" {
		t.Errorf("expected ok=false with guidance note for MoE config, got ok=%v note=%q", ok, note)
	}
}

func TestSlidingWindowLayers(t *testing.T) {
	raw := []byte(`{
		"model_type": "mistral",
		"num_hidden_layers": 32,
		"hidden_size": 4096,
		"num_attention_heads": 32,
		"num_key_value_heads": 8,
		"sliding_window": 4096,
		"max_window_layers": 4
	}`)
	spec, err := Parse(raw)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}
	full, sliding := spec.FullAndSlidingLayers()
	if full != 4 || sliding != 28 {
		t.Errorf("FullAndSlidingLayers() = (%d, %d), want (4, 28)", full, sliding)
	}
}

func TestParseErrors(t *testing.T) {
	cases := []struct {
		name string
		json string
	}{
		{"invalid json", `{not-json`},
		{"missing layers", `{"hidden_size":4096,"num_attention_heads":32}`},
		{"invalid kv heads", `{"num_hidden_layers":32,"hidden_size":4096,"num_attention_heads":32,"num_key_value_heads":64}`},
		{"indivisible head dim", `{"num_hidden_layers":32,"hidden_size":4097,"num_attention_heads":32}`},
		{"mla missing rope dim", `{"num_hidden_layers":32,"hidden_size":4096,"num_attention_heads":32,"kv_lora_rank":512}`},
		{"negative head dim", `{"num_hidden_layers":32,"hidden_size":4096,"num_attention_heads":32,"head_dim":-1}`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := Parse([]byte(tc.json)); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}
}
