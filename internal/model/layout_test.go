package model

import (
	"math"
	"path/filepath"
	"strings"
	"testing"
)

func TestDecoderFamilies(t *testing.T) {
	for _, tt := range []struct {
		file                               string
		full, sliding, heads, expertLayers int
		params                             float64 // billions, zero means require a full-model override
	}{
		{"gpt2", 12, 0, 12, 0, .124439808},
		{"falcon-7b-mqa", 32, 0, 1, 0, 7.21718976},
		{"qwen3-8b", 36, 0, 8, 0, 8.19073536},
		{"qwen3-30b-a3b", 48, 0, 4, 48, 30.532122624},
		{"mixtral-8x7b", 32, 0, 8, 32, 46.702792704},
		{"mistral-7b-v0.1", 0, 32, 8, 0, 7.241732096},
		{"phi3-mini-4k", 0, 32, 32, 0, 3.821079552},
		{"gemma3-4b", 5, 29, 4, 0, 0},
		{"gpt-oss-20b", 12, 12, 8, 0, 0},
	} {
		t.Run(tt.file, func(t *testing.T) {
			s, err := LoadFile(filepath.Join("..", "..", "testdata", tt.file+".json"))
			if err != nil {
				t.Fatal(err)
			}
			full, sliding := s.FullAndSlidingLayers()
			if full != tt.full || sliding != tt.sliding || s.NumKeyValueHeads != tt.heads || s.ExpertLayers != tt.expertLayers {
				t.Errorf("unexpected layout: %+v", s)
			}
			p, ok, note := s.EstimateParamsBillions()
			if ok != (tt.params != 0) || math.Abs(p-tt.params) > 1e-10 || note == "" {
				t.Errorf("estimate %.9fB, expected %.9fB (%s)", p, tt.params, note)
			}
		})
	}
}

func TestSparseLayerSelection(t *testing.T) {
	// Routed layers at zero-based indices 1,3,5. Layer 3 is dense by exception.
	s, err := Parse([]byte(`{"model_type":"qwen3_moe","num_hidden_layers":6,
 "hidden_size":8,"num_attention_heads":2,"num_key_value_heads":1,
 "vocab_size":16,"intermediate_size":16,"moe_intermediate_size":4,
 "num_experts":4,"decoder_sparse_step":2,"mlp_only_layers":[3]}`))
	if err != nil {
		t.Fatal(err)
	}
	// embeddings 256, attention 6*192, norms 104+48, dense 4*384,
	// routed blocks 2*4*(3*8*4+8) including router weights.
	p, ok, _ := s.EstimateParamsBillions()
	if s.ExpertLayers != 2 || !ok || math.Round(p*1e9) != 3928 {
		t.Errorf("unexpected sparse model %+v, params %.0f", s, p*1e9)
	}
}

func TestLayoutGuards(t *testing.T) {
	for _, fields := range []string{
		`"layer_types":["full_attention"]`,
		`"layer_types":["sliding_attention","full_attention"]`,
		`"layer_types":["linear_attention","full_attention"]`,
		`"sliding_window":32,"use_sliding_window":false,"layer_types":["sliding_attention","full_attention"]`,
		`"sliding_window":256,"sliding_window_pattern":0`,
		`"model_type":"qwen3_moe","num_experts":8,"decoder_sparse_step":0`,
		`"num_experts":8,"num_local_experts":4`,
		`"is_encoder_decoder":true`,
		`"kv_lora_rank":-1`,
		`"num_key_value_heads":3`,
		`"head_dim":9223372036854775807`,
	} {
		if _, err := Parse([]byte(`{"num_hidden_layers":2,"hidden_size":128,"num_attention_heads":4,` + fields + "}")); err == nil {
			t.Errorf("accepted %s", fields)
		}
	}
	s, err := Parse([]byte(`{"num_hidden_layers":2,"hidden_size":128,"num_attention_heads":4,"num_experts":64,"vocab_size":10,"intermediate_size":128}`))
	if err != nil {
		t.Fatal(err)
	}
	if _, ok, msg := s.EstimateParamsBillions(); ok || !strings.Contains(msg, "params_b") {
		t.Fatal("unsupported experts treated as dense")
	}
}

func TestFalconGroupedDecoder(t *testing.T) {
	s, err := Parse([]byte(`{"model_type":"falcon","new_decoder_architecture":true,
 "multi_query":true,"num_kv_heads":2,"num_attention_heads":8,"hidden_size":128,"num_hidden_layers":1}`))
	if err != nil || s.NumKeyValueHeads != 2 || s.AttentionType != AttentionGQA {
		t.Errorf("got %+v %v", s, err)
	}
}
