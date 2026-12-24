package budget

import (
	"fmt"
	"github.com/Yashraj-Jangra/kvgate/internal/config"
	"github.com/Yashraj-Jangra/kvgate/internal/model"
)

// Input keeps the source and units attached when exporting a plan.
type Input struct {
	Name   string `json:"name"`
	Kind   string `json:"kind"`
	Value  string `json:"value"`
	Unit   string `json:"unit,omitempty"`
	Source string `json:"source"`
}

func (r *Result) trace(c *config.Config, s *model.Spec, bpp, kvBPE float64) {
	add := func(name, kind string, value any, unit, source string) {
		r.Inputs = append(r.Inputs, Input{name, kind, fmt.Sprint(value), unit, source})
	}
	origin := s.Source
	if origin == "" {
		origin = s.Name
	}
	add("model", "declared", s.Name, "", origin)
	revision := s.Revision
	if revision == "" {
		revision = "unspecified"
	} else {
		add("revision", "declared", revision, "", "model_revision")
	}
	r.Assumptions = append(r.Assumptions, fmt.Sprintf("Model %q, revision %q (declared source %q).", s.Name, revision, origin))
	kind, source := "declared", "params_b"
	if r.ParamsEstimated {
		kind, source = "estimated", "model dimensions"
	}
	add("parameters", kind, r.ParamsB, "billion", source)
	add("weight_dtype", "assumed", r.WeightDtype, "", "weight_dtype")
	add("GPU weights", "calculated", r.WeightGiB, "GiB", "parameter count and runtime layout")
	if c.QuantGroupSize > 0 {
		add("group width", "assumed", c.QuantGroupSize, "parameters", "quant_group_size")
		add("group scale", "assumed", c.QuantScaleBytes, "bytes/group", "quant_scale_bytes")
		add("group zero point", "assumed", c.QuantZeroBytes, "bytes/group", "quant_zero_bytes")
	}
	if c.CPUBudgetGB != nil {
		add("offload", "assumed", c.CPUOffloadGB, "GiB", "cpu_offload_gb")
		add("CPU budget", "declared", *c.CPUBudgetGB, "GiB", "cpu_budget_gb")
	}
	if len(c.DeviceWeightFractions) > 0 {
		add("weight placement", "assumed", c.DeviceWeightFractions, "fraction/device", "device_weight_fractions")
	}
	if len(c.DeviceOverheadGB) > 0 {
		add("device buffers", "assumed", c.DeviceOverheadGB, "GiB/device", "device_overhead_gb")
	}
	add("overhead uncertainty", "assumed", c.OverheadUncertaintyGB, "GiB", "overhead_uncertainty_gb")
	if c.MaxVRAMPct != nil {
		add("utilization limit", "declared", *c.MaxVRAMPct, "%", "max_vram_pct")
	}
	if c.MaxVRAMDeltaPct != nil {
		add("regression limit", "declared", *c.MaxVRAMDeltaPct, "%", "max_vram_delta_pct")
	}
	if c.MinConcurrency != nil {
		add("physical concurrency floor", "declared", *c.MinConcurrency, "sequences", "min_concurrency")
	}
	if c.MaxPromptTokens != nil {
		add("prompt limit", "declared", *c.MaxPromptTokens, "tokens", "max_prompt_tokens")
	}
	r.Assumptions = append(r.Assumptions, fmt.Sprintf("Weight source: %gB %s (%s) × %g bytes/parameter in %s before group padding, metadata or offload. Runtime conversions and other padding require a separate buffer.", r.ParamsB, kind, source, bpp, r.WeightDtype))
	if s.Payload != nil {
		r.Checkpoint = s.Payload
		add("checkpoint", "measured", s.Payload.Bytes, "bytes", s.Checkpoint)
		r.Assumptions = append(r.Assumptions, fmt.Sprintf("Measured %s payload %d bytes (%.6f GiB) from %q. Disk evidence only. It cannot lower the runtime estimate.", s.Payload.Format, s.Payload.Bytes, float64(s.Payload.Bytes)/BytesPerGiB, s.Checkpoint))
	}
	if p, ok := LookupPreset(c.GPU); ok {
		add("nominal capacity", "declared", p.VRAMGiB, "GiB/device", p.Name)
		if c.VRAMGB != nil {
			r.Assumptions = append(r.Assumptions, fmt.Sprintf("Nominal %.3f GiB/device, declared usable %.3f GiB/device from vram_gb.", p.VRAMGiB, *c.VRAMGB))
		}
	}
	if c.VRAMGB != nil {
		add("usable capacity", "declared", *c.VRAMGB, "GiB/device", "vram_gb")
	} else {
		add("usable capacity", "assumed", r.TotalVRAMGiB/float64(r.GPUCount), "GiB/device", "nominal preset")
	}
	add("devices", "assumed", r.GPUCount, "devices", "gpu_count")
	add("KV dtype", "assumed", r.KVDtype, "", "kv_dtype")
	add("KV layout", "calculated", s.KVElementsPerTokenPerLayer(), "elements/token/layer", origin)
	add("layers", "declared", r.NumLayers, "layers", origin)
	add("KV heads", "calculated", s.NumKeyValueHeads, "heads", origin)
	add("attention heads", "declared", s.NumAttentionHeads, "heads", origin)
	add("window", "calculated", s.SlidingWindow, "tokens", origin)
	add("tensor parallel", "assumed", c.TensorParallel, "", "tensor_parallel")
	add("full cache", "assumed", c.FullKVCache, "", "full_kv_cache")
	add("replication", "calculated", r.KVReplication, "copies", "tensor_parallel and KV heads")
	add("block", "assumed", r.BlockSize, "tokens", "block_size")
	add("concurrency", "assumed", r.Concurrency, "sequences", "concurrency")
	if c.MaxModelLen == 0 {
		add("context", "declared", r.MaxModelLen, "tokens", origin)
	} else {
		add("context", "assumed", r.MaxModelLen, "tokens", "max_model_len")
	}
	add("output", "assumed", r.OutputTokens, "tokens", "output_tokens")
	kind, source = "assumed", "no prompt"
	if r.Prompt.Source != "" {
		kind, source = "declared", r.Prompt.Source
		if r.Prompt.Estimated {
			kind = "estimated"
		} else if r.Prompt.Method == "local-wordlevel" {
			kind = "calculated"
		}
		r.Assumptions = append(r.Assumptions, fmt.Sprintf("Prompt %d tokens, %s from %q.", r.Prompt.Tokens, r.Prompt.Label, source))
	}
	add("prompt", kind, r.Prompt.Tokens, "tokens", source)
	add("fixed overhead", "assumed", r.OverheadFixedGiB, "GiB", "overhead_gb")
	add("proportional overhead", "assumed", r.OverheadPct, "%", "overhead_pct")
	r.Assumptions = append(r.Assumptions, fmt.Sprintf("KV: %d elements/token/layer × %g bytes × %d copies × rounded tokens across %d full and %d windowed layers × %d sequences. Context %d, prompt %d, output reserve %d tokens.", s.KVElementsPerTokenPerLayer(), kvBPE, r.KVReplication, r.FullLayers, r.SlidingLayers, r.Concurrency, r.MaxModelLen, r.Prompt.Tokens, r.OutputTokens))
}
