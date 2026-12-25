// Package engine pins planning conventions. It never queries an installed runtime.
package engine

import (
	"fmt"
	"math"
)

type Profile struct {
	ID            string  `json:"id"`
	Version       string  `json:"version"`
	Cache         string  `json:"cache"`
	AllocationPct float64 `json:"allocation_pct"`
	Source        string  `json:"source"`
}

// Apart from vLLM's documented 90%, 100% means no additional planning cap.
// Reserve full contexts for runtimes where window eviction is unverified.
var profiles = []Profile{
	{"vllm", "0.10.0", "paged", 90, "https://docs.vllm.ai/en/v0.10.0/configuration/engine_args.html"},
	{"llama.cpp", "b6000", "context slots", 100, "https://github.com/ggml-org/llama.cpp/blob/b6000/tools/server/README.md"},
	{"sglang", "0.4.9", "paged radix cache", 100, "https://github.com/sgl-project/sglang/releases/tag/v0.4.9"},
	{"tensorrt-llm", "0.20.0", "paged", 100, "https://github.com/NVIDIA/TensorRT-LLM/releases/tag/v0.20.0"},
	{"ollama", "0.11.0", "parallel contexts", 100, "https://github.com/ollama/ollama/releases/tag/v0.11.0"},
	{"tgi", "3.3.4", "batch token pool", 100, "https://github.com/huggingface/text-generation-inference/releases/tag/v3.3.4"},
	{"mlx", "0.26.0", "MLX-LM unified memory", 100, "https://github.com/ml-explore/mlx-lm/releases/tag/v0.26.0"},
}

func List() []Profile { return append([]Profile(nil), profiles...) }

type Options struct {
	ID              string   `yaml:"id" json:"id"`
	AllocationPct   *float64 `yaml:"allocation_pct,omitempty" json:"allocation_pct,omitempty"`
	CommunicationGB float64  `yaml:"communication_gb,omitempty" json:"communication_gb"`
	DraftGB         float64  `yaml:"draft_gb,omitempty" json:"draft_gb"`
	LoRAGB          float64  `yaml:"lora_pool_gb,omitempty" json:"lora_pool_gb"`
	PrefixSharing   bool     `yaml:"prefix_sharing,omitempty" json:"prefix_sharing"`
}

func (o Options) Extra() float64 { return o.CommunicationGB + o.DraftGB + o.LoRAGB }
func (o Options) Resolve() (Profile, error) {
	if o == (Options{}) {
		return Profile{}, nil
	}
	for _, p := range profiles {
		if o.ID != p.ID {
			continue
		}
		if o.AllocationPct != nil {
			p.AllocationPct = *o.AllocationPct
		}
		if !(p.AllocationPct > 0 && p.AllocationPct <= 100) || !(o.CommunicationGB >= 0 && o.DraftGB >= 0 && o.LoRAGB >= 0) || math.IsInf(o.Extra(), 0) {
			return Profile{}, fmt.Errorf("engine allocation_pct must be in (0,100] and buffers finite nonnegative GiB")
		}
		return p, nil
	}
	return Profile{}, fmt.Errorf("unknown engine.id %q (see kvgate engines)", o.ID)
}
