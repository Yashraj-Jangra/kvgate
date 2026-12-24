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
