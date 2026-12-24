package model

import (
	"fmt"
	"math"
)

// Normalize only documented aliases. Do not guess dimensions from a model name.
func (r *RawConfig) normalize() error {
	if r.NumKVHeads != nil && r.NumKeyValueHeads != nil && *r.NumKVHeads != *r.NumKeyValueHeads {
		return fmt.Errorf("conflicting num_kv_heads and num_key_value_heads")
	}
	if derefInt(r.MaxPositionEmbeddings) < 0 || derefInt(r.VocabSize) < 0 || derefInt(r.IntermediateSize) < 0 || r.MoEIntermediateSize < 0 || r.SharedExperts < 0 {
		return fmt.Errorf("negative model dimension or expert count")
	}
	if derefInt(r.KVLoraRank) == 0 && (derefInt(r.QKNopeHeadDim) != 0 || derefInt(r.QKRopeHeadDim) != 0) {
		return fmt.Errorf("split QK dimensions require a supported MLA layout with positive kv_lora_rank")
	}
	if r.IsEncoderDecoder || r.TextConfig != nil {
		return fmt.Errorf("expected a single decoder text_config")
	}
	if r.TorchDtype == "" {
		r.TorchDtype = r.Dtype
	}
	if r.KVLoraRank != nil && *r.KVLoraRank < 0 {
		return fmt.Errorf("negative kv_lora_rank")
	}
	if r.HeadDim != nil && *r.HeadDim <= 0 {
		return fmt.Errorf("invalid head_dim")
	}
	if r.ModelType == "gpt2" {
		if r.HiddenSize == 0 {
			r.HiddenSize = derefInt(r.NEmbd)
		}
		if r.NumHiddenLayers == 0 {
			r.NumHiddenLayers = derefInt(r.NLayer)
		}
		if r.NumAttentionHeads == 0 {
			r.NumAttentionHeads = derefInt(r.NHead)
		}
		if r.MaxPositionEmbeddings == nil {
			r.MaxPositionEmbeddings = r.NPositions
		}
		if r.IntermediateSize == nil {
			r.IntermediateSize = r.NInner
		}
		if r.TieWordEmbeddings == nil {
			tied := true
			r.TieWordEmbeddings = &tied
		}
	}
	if r.ModelType == "falcon" {
		if r.MaxPositionEmbeddings == nil {
			n := 2048
			r.MaxPositionEmbeddings = &n
		}
		if r.IntermediateSize == nil {
			r.IntermediateSize = r.FFNHiddenSize
		}
		if !r.NewDecoder && (r.MultiQuery == nil || *r.MultiQuery) && r.NumKeyValueHeads == nil {
			one := 1
			r.NumKeyValueHeads = &one
		}
	}
	if r.NumKeyValueHeads == nil {
		r.NumKeyValueHeads = r.NumKVHeads
	}
	if r.NumKeyValueHeads != nil && *r.NumKeyValueHeads > 0 && derefInt(r.KVLoraRank) == 0 && r.NumAttentionHeads%*r.NumKeyValueHeads != 0 {
		return fmt.Errorf("num_attention_heads must be divisible by num_key_value_heads")
	}
	if (r.ModelType == "gpt2" || r.ModelType == "falcon") && r.IntermediateSize == nil && r.HiddenSize > 0 {
		if r.HiddenSize > math.MaxInt/4 {
			return fmt.Errorf("feed-forward dimension overflow")
		}
		width := 4 * r.HiddenSize
		r.IntermediateSize = &width
	}
	return nil
}

func (s *Spec) populateExperts(r *RawConfig) error {
	for _, count := range []*int{r.NumExperts, r.NumLocalExperts, r.NumRoutedExperts} {
		if count == nil {
			continue
		}
		if *count < 0 || (s.ExpertCount != 0 && s.ExpertCount != *count) {
			return fmt.Errorf("invalid or conflicting expert counts")
		}
		s.ExpertCount = *count
	}
	s.IsMoE = s.ExpertCount > 1 || r.ModelType == "qwen3_moe" || r.ModelType == "mixtral" || r.ModelType == "gpt_oss"
	if !s.IsMoE || s.ExpertCount < 2 || r.SharedExperts != 0 {
		return nil
	}
	switch r.ModelType {
	case "mixtral":
		s.ExpertLayers = s.NumHiddenLayers
		s.ExpertWidth = s.IntermediateSize
	case "qwen3_moe":
		step := 1
		if r.DecoderSparseStep != nil {
			step = *r.DecoderSparseStep
		}
		if step < 1 {
			return fmt.Errorf("decoder_sparse_step must be positive")
		}
		s.ExpertLayers = s.NumHiddenLayers / step
		seen := map[int]bool{}
		for _, i := range r.MLPOnlyLayers {
			if i < 0 || i >= s.NumHiddenLayers || seen[i] {
				return fmt.Errorf("invalid mlp_only_layers index %d", i)
			}
			seen[i] = true
			if (i+1)%step == 0 {
				s.ExpertLayers--
			}
		}
		s.ExpertWidth = r.MoEIntermediateSize
	}
	return nil
}

func populateSlidingWindow(s *Spec, r *RawConfig) error {
	window := derefInt(r.SlidingWindow)
	disabled := r.UseSlidingWindow != nil && !*r.UseSlidingWindow
	if window < 0 || derefInt(r.MaxWindowLayers) < 0 || !disabled && window > 0 && derefInt(r.MaxWindowLayers) > s.NumHiddenLayers {
		return fmt.Errorf("sliding_window or max_window_layers outside supported range")
	}
	if r.LayerTypes != nil {
		if len(r.LayerTypes) != s.NumHiddenLayers {
			return fmt.Errorf("layer_types length must equal num_hidden_layers")
		}
		full := 0
		for i, kind := range r.LayerTypes {
			switch kind {
			case "full_attention":
				full++
			case "sliding_attention":
				if window <= 0 || disabled {
					return fmt.Errorf("sliding_attention requires an enabled positive sliding_window")
				}
			default:
				return fmt.Errorf("unsupported layer_types[%d] %q: cannot size its cache", i, kind)
			}
		}
		if full == s.NumHiddenLayers {
			return nil
		}
		s.SlidingWindow, s.MaxWindowLayers, s.HasMaxWindowLayers = window, full, true
		return nil
	}
	if disabled {
		return nil
	}
	if window == 0 {
		if r.WindowPattern != nil || (r.UseSlidingWindow != nil && *r.UseSlidingWindow) {
			return fmt.Errorf("sliding_window must be positive when enabled")
		}
		return nil
	}
	s.SlidingWindow = window
	switch {
	case r.WindowPattern != nil || r.ModelType == "gemma3_text":
		pattern := 6
		if r.WindowPattern != nil {
			pattern = *r.WindowPattern
		}
		if pattern <= 0 {
			return fmt.Errorf("sliding_window_pattern must be positive")
		}
		s.MaxWindowLayers, s.HasMaxWindowLayers = s.NumHiddenLayers/pattern, true
	case r.ModelType == "gemma2":
		s.MaxWindowLayers, s.HasMaxWindowLayers = s.NumHiddenLayers/2, true
	case r.MaxWindowLayers != nil:
		s.MaxWindowLayers, s.HasMaxWindowLayers = *r.MaxWindowLayers, true
	}
	return nil
}
