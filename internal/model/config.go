package model

import (
	"github.com/Yashraj-Jangra/kvgate/internal/localfile"

	"encoding/json"
	"fmt"
	"math"
	"path/filepath"
	"strings"
	"unicode/utf8"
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
	Quantization          json.RawMessage `json:"quantization_config"`
	TextConfig            *RawConfig      `json:"text_config"`
	IsEncoderDecoder      bool            `json:"is_encoder_decoder"`
	NLayer                *int            `json:"n_layer"`
	NHead                 *int            `json:"n_head"`
	NEmbd                 *int            `json:"n_embd"`
	NPositions            *int            `json:"n_positions"`
	NInner                *int            `json:"n_inner"`
	FFNHiddenSize         *int            `json:"ffn_hidden_size"`
	NumKVHeads            *int            `json:"num_kv_heads"`
	MultiQuery            *bool           `json:"multi_query"`
	NewDecoder            bool            `json:"new_decoder_architecture"`
	LayerTypes            []string        `json:"layer_types"`
	WindowPattern         *int            `json:"sliding_window_pattern"`
	NumExperts            *int            `json:"num_experts"`
	MoEIntermediateSize   int             `json:"moe_intermediate_size"`
	DecoderSparseStep     *int            `json:"decoder_sparse_step"`
	MLPOnlyLayers         []int           `json:"mlp_only_layers"`
	SharedExperts         int             `json:"n_shared_experts"`
	Dtype                 string          `json:"dtype"`
	Architectures         []string        `json:"architectures"`
	ModelType             string          `json:"model_type"`
	NumHiddenLayers       int             `json:"num_hidden_layers"`
	HiddenSize            int             `json:"hidden_size"`
	NumAttentionHeads     int             `json:"num_attention_heads"`
	NumKeyValueHeads      *int            `json:"num_key_value_heads"`
	HeadDim               *int            `json:"head_dim"`
	VHeadDim              *int            `json:"v_head_dim"`
	QKNopeHeadDim         *int            `json:"qk_nope_head_dim"`
	QKRopeHeadDim         *int            `json:"qk_rope_head_dim"`
	KVLoraRank            *int            `json:"kv_lora_rank"`
	SlidingWindow         *int            `json:"sliding_window"`
	UseSlidingWindow      *bool           `json:"use_sliding_window"`
	MaxWindowLayers       *int            `json:"max_window_layers"`
	IntermediateSize      *int            `json:"intermediate_size"`
	VocabSize             *int            `json:"vocab_size"`
	TieWordEmbeddings     *bool           `json:"tie_word_embeddings"`
	MaxPositionEmbeddings *int            `json:"max_position_embeddings"`
	TorchDtype            string          `json:"torch_dtype"`
	NumLocalExperts       *int            `json:"num_local_experts"`
	NumRoutedExperts      *int            `json:"n_routed_experts"`
}

// Spec holds validated, normalized architecture dimensions derived from a
// Hugging Face config.json file.
type Spec struct {
	Source, Revision, Checkpoint string
	Payload                      *Payload
	Nested                       bool
	ExpertLayers                 int
	ExpertWidth                  int
	Name                         string
	ModelType                    string
	AttentionType                AttentionType
	NumHiddenLayers              int
	HiddenSize                   int
	NumAttentionHeads            int
	NumKeyValueHeads             int
	HeadDim                      int
	VHeadDim                     int
	QKNopeHeadDim                int
	QKRopeHeadDim                int
	KVLoraRank                   int
	SlidingWindow                int
	MaxWindowLayers              int
	HasMaxWindowLayers           bool
	IntermediateSize             int
	VocabSize                    int
	TieWordEmbeddings            bool
	MaxPositionEmbeddings        int
	TorchDtype                   string
	IsMoE                        bool
	ExpertCount                  int
	Warnings                     []string
}

// LoadFile reads and parses a Hugging Face config.json file from disk.
func LoadFile(path string) (*Spec, error) {
	data, err := localfile.Read(path, localfile.Model)
	if err != nil {
		return nil, fmt.Errorf("read model config %q: %w", path, err)
	}
	spec, err := Parse(data)
	if err != nil {
		return nil, fmt.Errorf("parse model config %q: %w", path, err)
	}
	spec.Source = filepath.Base(path)
	return spec, nil
}

// LoadInputs reads file evidence only at startup, never from web requests.
func LoadInputs(path, checkpoint, revision string) (*Spec, error) {
	s, err := LoadFile(path)
	if err != nil {
		return nil, err
	}
	s.Revision = revision
	if checkpoint != "" {
		s.Checkpoint = filepath.Base(checkpoint)
		s.Payload, err = MeasureCheckpoint(checkpoint)
		if err != nil {
			return nil, fmt.Errorf("checkpoint %q: %w", checkpoint, err)
		}
	}
	return s, nil
}

// Parse validates raw Hugging Face config.json bytes into a normalized Spec.
func Parse(data []byte) (*Spec, error) {
	if !utf8.Valid(data) {
		return nil, fmt.Errorf("model config must be UTF-8")
	}
	fields, err := indexFields(data)
	if err != nil {
		return nil, fmt.Errorf("invalid json: %w", err)
	}
	if text := fields["text_config"]; text != nil && string(text) != "null" {
		if _, err := indexFields(text); err != nil {
			return nil, fmt.Errorf("invalid text_config: %w", err)
		}
	}
	var raw RawConfig
	if err := json.Unmarshal(data, &raw); err != nil {
		return nil, fmt.Errorf("invalid json: %w", err)
	}
	quantized := len(raw.Quantization) > 0 && string(raw.Quantization) != "null"
	nested := raw.TextConfig != nil
	if raw.IsEncoderDecoder {
		return nil, fmt.Errorf("encoder-decoder caches are unsupported")
	}
	if nested {
		outer := raw
		raw = *raw.TextConfig
		if len(outer.Architectures) > 0 {
			raw.Architectures = outer.Architectures
		}
		if raw.TieWordEmbeddings == nil {
			raw.TieWordEmbeddings = outer.TieWordEmbeddings
		}
	}
	if err := raw.normalize(); err != nil {
		return nil, err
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
		Nested:                nested,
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

	if nested {
		spec.Warnings = append(spec.Warnings, "Using text_config for the decoder cache. Supply total model parameters and include any image or audio tokens in prompt_tokens. Encoder and projector working memory is excluded.")
	}
	if quantized || (len(raw.Quantization) > 0 && string(raw.Quantization) != "null") {
		spec.Warnings = append(spec.Warnings, "Checkpoint includes quantization_config. Weight estimates use the selected uniform weight_dtype and only explicitly configured group metadata. Mixed precision is excluded.")
	}
	if err := spec.populateExperts(&raw); err != nil {
		return nil, err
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

	if err := populateSlidingWindow(spec, &raw); err != nil {
		return nil, err
	}
	// Prove the public integer KV products fit before callers use them.
	if spec.AttentionType != AttentionMLA {
		if spec.HeadDim > math.MaxInt-spec.VHeadDim || int64(spec.HeadDim+spec.VHeadDim) > math.MaxInt64/int64(spec.NumKeyValueHeads) {
			return nil, fmt.Errorf("KV dimensions overflow")
		}
	}
	if spec.KVElementsPerTokenPerLayer() > math.MaxInt64/int64(spec.NumHiddenLayers) {
		return nil, fmt.Errorf("KV layer count overflows")
	}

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
	if max(kvLoraRank, derefInt(raw.QKNopeHeadDim)) > math.MaxInt-*raw.QKRopeHeadDim {
		return fmt.Errorf("MLA dimensions overflow")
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

// EstimateParamsBillions counts resident parameters. In particular, sparse
// routing reduces work per token, but does not unload the other experts.
func (s *Spec) EstimateParamsBillions() (float64, bool, string) {
	if s.Nested {
		return 0, false, "nested text_config needs params_b for the entire model"
	}
	if s.IsMoE && (s.ExpertLayers == 0 || s.ExpertWidth <= 0) {
		return 0, false, fmt.Sprintf("MoE config (%d experts) needs params_b for the entire model", s.ExpertCount)
	}
	if s.VocabSize <= 0 || (s.IntermediateSize <= 0 && s.ExpertLayers < s.NumHiddenLayers) {
		return 0, false, "vocab_size or intermediate_size missing; set params_b explicitly"
	}
	// Convert before multiplying to avoid wrapping large integer products.
	h, layers, inter := float64(s.HiddenSize), float64(s.NumHiddenLayers), float64(s.IntermediateSize)
	heads, kv := float64(s.NumAttentionHeads), float64(s.NumKeyValueHeads)
	d, v := float64(s.HeadDim), float64(s.VHeadDim)
	embed := float64(s.VocabSize) * h
	if !s.TieWordEmbeddings {
		embed *= 2
	}
	attn := h * (heads + kv) * (d + v)
	dense := 3 * h * inter
	norm := (2*layers + 1) * h
	note := "estimated from dense SwiGLU architecture dimensions"
	if s.AttentionType == AttentionMLA {
		rank, rope, nope := float64(s.KVLoraRank), float64(s.QKRopeHeadDim), float64(s.QKNopeHeadDim)
		out := heads * v
		if out == 0 {
			out = h
		}
		attn = h*heads*(nope+rope) + h*(rank+rope) + rank*heads*(nope+v) + out*h
		note = "estimated dense MLA projections without query compression"
	}
	switch s.ModelType {
	case "gpt2":
		if s.MaxPositionEmbeddings <= 0 {
			return 0, false, "GPT-2 needs n_positions or explicit params_b"
		}
		embed += h * float64(s.MaxPositionEmbeddings)
		// QKV and output biases, two affine layer norms and two MLP biases.
		attn += 4 * h
		dense = 2*h*inter + inter + h
		norm = (4*layers + 2) * h
		note = "estimated GPT-2 embeddings, positions, projections, biases and layer norms"
	case "falcon":
		dense = 2 * h * inter
		norm = (layers + 1) * 2 * h
		note = "estimated Falcon two-projection MLP with one affine norm per block"
	case "qwen3", "qwen3_moe":
		norm += layers * 2 * d
	}
	expertLayers := float64(s.ExpertLayers)
	mlp := (layers - expertLayers) * dense
	if s.IsMoE {
		mlp += expertLayers * float64(s.ExpertCount) * h * (3*float64(s.ExpertWidth) + 1)
		note = fmt.Sprintf("estimated all %d resident experts and router in each of %d MoE layers", s.ExpertCount, s.ExpertLayers)
	}
	total := embed + layers*attn + norm + mlp
	if total <= 0 || total >= float64(math.MaxInt64) {
		return 0, false, "parameter estimate outside supported range"
	}
	return total / 1e9, true, note
}

func derefInt(p *int) int {
	if p == nil {
		return 0
	}
	return *p
}
