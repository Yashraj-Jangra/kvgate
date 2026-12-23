package model

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
)

// AttentionType identifies the KV cache layout used by a transformer model.
type AttentionType string

const (
	AttentionMHA AttentionType = "mha"
	AttentionGQA AttentionType = "gqa"
	AttentionMQA AttentionType = "mqa"
	AttentionMLA AttentionType = "mla"
)

// RawConfig captures the subset of Hugging Face config.json fields needed for
// deterministic weight and KV-cache sizing.
type RawConfig struct {
	Architectures         []string `json:"architectures"`
	ModelType             string   `json:"model_type"`
	NumHiddenLayers       int      `json:"num_hidden_layers"`
	HiddenSize            int      `json:"hidden_size"`
	NumAttentionHeads     int      `json:"num_attention_heads"`
	NumKeyValueHeads      *int     `json:"num_key_value_heads"`
	HeadDim               *int     `json:"head_dim"`
	VHeadDim              *int     `json:"v_head_dim"`
	QKNopeHeadDim         *int     `json:"qk_nope_head_dim"`
	QKRopeHeadDim         *int     `json:"qk_rope_head_dim"`
	KVLoraRank            *int     `json:"kv_lora_rank"`
	SlidingWindow         *int     `json:"sliding_window"`
	UseSlidingWindow      *bool    `json:"use_sliding_window"`
	MaxWindowLayers       *int     `json:"max_window_layers"`
	IntermediateSize      *int     `json:"intermediate_size"`
	VocabSize             *int     `json:"vocab_size"`
	TieWordEmbeddings     *bool    `json:"tie_word_embeddings"`
	MaxPositionEmbeddings *int     `json:"max_position_embeddings"`
	TorchDtype            string   `json:"torch_dtype"`
	NumLocalExperts       *int     `json:"num_local_experts"`
	NumRoutedExperts      *int     `json:"n_routed_experts"`
}

// Spec holds validated, normalized architecture dimensions derived from a
// Hugging Face config.json file.
type Spec struct {
	Name                  string
	ModelType             string
	AttentionType         AttentionType
	NumHiddenLayers       int
	HiddenSize            int
	NumAttentionHeads     int
	NumKeyValueHeads      int
	HeadDim               int
	VHeadDim              int
	QKNopeHeadDim         int
	QKRopeHeadDim         int
	KVLoraRank            int
	SlidingWindow         int
	MaxWindowLayers       int
	HasMaxWindowLayers    bool
	IntermediateSize      int
	VocabSize             int
	TieWordEmbeddings     bool
	MaxPositionEmbeddings int
	TorchDtype            string
	IsMoE                 bool
	ExpertCount           int
	Warnings              []string
}

// LoadFile reads and parses a Hugging Face config.json file from disk.
func LoadFile(path string) (*Spec, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read model config %q: %w", path, err)
	}
	spec, err := Parse(data)
	if err != nil {
		return nil, fmt.Errorf("parse model config %q: %w", path, err)
	}
	return spec, nil
}

// Parse validates raw Hugging Face config.json bytes into a normalized Spec.
func Parse(data []byte) (*Spec, error) {
	var raw RawConfig
	if err := json.Unmarshal(data, &raw); err != nil {
		return nil, fmt.Errorf("invalid json: %w", err)
	}

	if raw.NumHiddenLayers <= 0 {
		return nil, fmt.Errorf("missing or invalid num_hidden_layers: %d", raw.NumHiddenLayers)
	}
	if raw.HiddenSize <= 0 {
		return nil, fmt.Errorf("missing or invalid hidden_size: %d", raw.HiddenSize)
	}
	if raw.NumAttentionHeads <= 0 {
		return nil, fmt.Errorf("missing or invalid num_attention_heads: %d", raw.NumAttentionHeads)
	}

	name := strings.TrimSpace(raw.ModelType)
	if len(raw.Architectures) > 0 && strings.TrimSpace(raw.Architectures[0]) != "" {
		name = strings.TrimSpace(raw.Architectures[0])
	}
	if name == "" {
		name = "unknown-model"
	}

	spec := &Spec{
		Name:                  name,
		ModelType:             strings.TrimSpace(raw.ModelType),
		NumHiddenLayers:       raw.NumHiddenLayers,
		HiddenSize:            raw.HiddenSize,
		NumAttentionHeads:     raw.NumAttentionHeads,
		TorchDtype:            strings.TrimSpace(raw.TorchDtype),
		MaxPositionEmbeddings: derefInt(raw.MaxPositionEmbeddings),
		IntermediateSize:      derefInt(raw.IntermediateSize),
		VocabSize:             derefInt(raw.VocabSize),
	}

	if raw.TieWordEmbeddings != nil {
		spec.TieWordEmbeddings = *raw.TieWordEmbeddings
	}

	if raw.NumLocalExperts != nil && *raw.NumLocalExperts > 1 {
		spec.IsMoE = true
		spec.ExpertCount = *raw.NumLocalExperts
	} else if raw.NumRoutedExperts != nil && *raw.NumRoutedExperts > 1 {
		spec.IsMoE = true
		spec.ExpertCount = *raw.NumRoutedExperts
	}

	if raw.KVLoraRank != nil && *raw.KVLoraRank > 0 {
		if err := populateMLA(spec, &raw); err != nil {
			return nil, err
		}
	} else {
		if err := populateStandardAttention(spec, &raw); err != nil {
			return nil, err
		}
	}

	populateSlidingWindow(spec, &raw)

	return spec, nil
}

func populateMLA(spec *Spec, raw *RawConfig) error {
	kvLoraRank := *raw.KVLoraRank
	if raw.QKRopeHeadDim == nil || *raw.QKRopeHeadDim <= 0 {
		return fmt.Errorf("mla config requires positive qk_rope_head_dim when kv_lora_rank=%d", kvLoraRank)
	}
	if raw.QKNopeHeadDim != nil && *raw.QKNopeHeadDim <= 0 {
		return fmt.Errorf("invalid qk_nope_head_dim: %d", *raw.QKNopeHeadDim)
	}
	if raw.VHeadDim != nil && *raw.VHeadDim <= 0 {
		return fmt.Errorf("invalid v_head_dim: %d", *raw.VHeadDim)
	}

	spec.AttentionType = AttentionMLA
	spec.KVLoraRank = kvLoraRank
	spec.QKRopeHeadDim = *raw.QKRopeHeadDim
	spec.QKNopeHeadDim = derefInt(raw.QKNopeHeadDim)
	spec.VHeadDim = derefInt(raw.VHeadDim)
	if raw.NumKeyValueHeads != nil {
		if *raw.NumKeyValueHeads <= 0 {
			return fmt.Errorf("invalid num_key_value_heads: %d", *raw.NumKeyValueHeads)
		}
		spec.NumKeyValueHeads = *raw.NumKeyValueHeads
	} else {
		spec.NumKeyValueHeads = raw.NumAttentionHeads
	}
	if raw.HeadDim != nil && *raw.HeadDim > 0 {
		spec.HeadDim = *raw.HeadDim
	} else {
		spec.HeadDim = spec.QKNopeHeadDim + spec.QKRopeHeadDim
	}
	spec.Warnings = append(spec.Warnings,
		"MLA KV cache uses compressed latent sizing (kv_lora_rank + qk_rope_head_dim per token per layer).")
	return nil
}

func populateStandardAttention(spec *Spec, raw *RawConfig) error {
	numKVHeads := raw.NumAttentionHeads
	if raw.NumKeyValueHeads != nil {
		if *raw.NumKeyValueHeads <= 0 || *raw.NumKeyValueHeads > raw.NumAttentionHeads {
			return fmt.Errorf("invalid num_key_value_heads: %d (must be between 1 and num_attention_heads=%d)",
				*raw.NumKeyValueHeads, raw.NumAttentionHeads)
		}
		numKVHeads = *raw.NumKeyValueHeads
	} else {
		spec.Warnings = append(spec.Warnings,
			"num_key_value_heads omitted; assuming MHA (num_key_value_heads = num_attention_heads).")
	}

	var headDim int
	if raw.HeadDim != nil {
		if *raw.HeadDim <= 0 {
			return fmt.Errorf("invalid head_dim: %d", *raw.HeadDim)
		}
		headDim = *raw.HeadDim
	} else {
		if raw.HiddenSize%raw.NumAttentionHeads != 0 {
			return fmt.Errorf("hidden_size (%d) is not divisible by num_attention_heads (%d); specify head_dim",
				raw.HiddenSize, raw.NumAttentionHeads)
		}
		headDim = raw.HiddenSize / raw.NumAttentionHeads
	}

	vHeadDim := headDim
	if raw.VHeadDim != nil {
		if *raw.VHeadDim <= 0 {
			return fmt.Errorf("invalid v_head_dim: %d", *raw.VHeadDim)
		}
		vHeadDim = *raw.VHeadDim
	}

	spec.NumKeyValueHeads = numKVHeads
	spec.HeadDim = headDim
	spec.VHeadDim = vHeadDim

	switch {
	case numKVHeads == 1:
		spec.AttentionType = AttentionMQA
	case numKVHeads < raw.NumAttentionHeads:
		spec.AttentionType = AttentionGQA
	default:
		spec.AttentionType = AttentionMHA
	}

	return nil
}

func populateSlidingWindow(spec *Spec, raw *RawConfig) {
	if raw.UseSlidingWindow != nil && !*raw.UseSlidingWindow {
		return
	}
	if raw.SlidingWindow == nil || *raw.SlidingWindow <= 0 {
		return
	}
	spec.SlidingWindow = *raw.SlidingWindow
	if raw.MaxWindowLayers != nil && *raw.MaxWindowLayers >= 0 {
		maxLayers := *raw.MaxWindowLayers
		if maxLayers > spec.NumHiddenLayers {
			maxLayers = spec.NumHiddenLayers
		}
		spec.MaxWindowLayers = maxLayers
		spec.HasMaxWindowLayers = true
	}
}

// KVElementsPerTokenPerLayer returns the number of scalar elements stored in KV
// cache per token per transformer layer.
func (s *Spec) KVElementsPerTokenPerLayer() int64 {
	if s.AttentionType == AttentionMLA {
		return int64(s.KVLoraRank + s.QKRopeHeadDim)
	}
	return int64(s.NumKeyValueHeads) * int64(s.HeadDim+s.VHeadDim)
}

// KVElementsPerToken returns the scalar KV cache elements stored per token across
// all layers without applying sliding-window truncation.
func (s *Spec) KVElementsPerToken() int64 {
	return int64(s.NumHiddenLayers) * s.KVElementsPerTokenPerLayer()
}

// FullAndSlidingLayers returns the split of layers that retain full sequence KV
// cache versus layers capped at SlidingWindow when sliding window attention is enabled.
func (s *Spec) FullAndSlidingLayers() (fullLayers int, slidingLayers int) {
	if s.SlidingWindow <= 0 {
		return s.NumHiddenLayers, 0
	}
	if s.HasMaxWindowLayers {
		return s.MaxWindowLayers, s.NumHiddenLayers - s.MaxWindowLayers
	}
	return 0, s.NumHiddenLayers
}

// EstimateParamsBillions produces a coarse dense-transformer parameter estimate
// in billions when params_b is not explicitly supplied. It returns ok=false when
// key dimensions (vocab_size or intermediate_size) are missing.
func (s *Spec) EstimateParamsBillions() (float64, bool, string) {
	if s.IsMoE {
		return 0, false, fmt.Sprintf("MoE config (%d experts); set params_b explicitly for accurate weight sizing", s.ExpertCount)
	}
	if s.VocabSize <= 0 || s.IntermediateSize <= 0 {
		return 0, false, "vocab_size or intermediate_size missing; set params_b explicitly"
	}

	h := int64(s.HiddenSize)
	inter := int64(s.IntermediateSize)
	layers := int64(s.NumHiddenLayers)

	embedParams := int64(s.VocabSize) * h
	if !s.TieWordEmbeddings {
		embedParams *= 2
	}

	var attnPerLayer int64
	if s.AttentionType == AttentionMLA {
		qDim := int64(s.NumAttentionHeads) * int64(s.QKNopeHeadDim+s.QKRopeHeadDim)
		vOutDim := int64(s.NumAttentionHeads) * int64(s.VHeadDim)
		if vOutDim == 0 {
			vOutDim = h
		}
		// Rough latent projection estimate for MLA without LoRA-Q metadata.
		attnPerLayer = h*qDim + h*int64(s.KVLoraRank+s.QKRopeHeadDim) + int64(s.KVLoraRank)*int64(s.NumAttentionHeads*(s.QKNopeHeadDim+s.VHeadDim)) + vOutDim*h
	} else {
		qDim := int64(s.NumAttentionHeads) * int64(s.HeadDim)
		kDim := int64(s.NumKeyValueHeads) * int64(s.HeadDim)
		vDim := int64(s.NumKeyValueHeads) * int64(s.VHeadDim)
		oDim := int64(s.NumAttentionHeads) * int64(s.VHeadDim)
		attnPerLayer = h*qDim + h*kDim + h*vDim + oDim*h
	}

	// SwiGLU MLP (gate + up + down) used by Llama/Qwen-family decoders.
	mlpPerLayer := 3 * h * inter
	normParams := layers*2*h + h

	total := float64(embedParams + layers*(attnPerLayer+mlpPerLayer) + normParams)
	return total / 1e9, true, "estimated from dense SwiGLU architecture dimensions; set params_b for exact weights"
}

func derefInt(p *int) int {
	if p == nil {
		return 0
	}
	return *p
}
