// Package deployment renders static, reviewable engine inputs. It never
// invokes an engine, pulls a model or executes a command.
package deployment

import (
	"bytes"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/Yashraj-Jangra/kvgate/internal/budget"
	"github.com/Yashraj-Jangra/kvgate/internal/config"
	"gopkg.in/yaml.v3"
)

var modelID = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_.-]*(/[a-zA-Z0-9][a-zA-Z0-9_.-]*)?(:[a-zA-Z0-9][a-zA-Z0-9_.-]*)?$`)

func Engine(target string) (string, error) {
	switch target {
	case "compose", "vllm":
		return "vllm", nil
	case "ollama":
		return "ollama", nil
	default:
		return "", fmt.Errorf("target must be vllm, ollama or compose")
	}
}

// Render is deliberately limited to mappings with explicit semantics.
// Workload-only constraints (prompt, gates and extra reservations) remain
// in the kvgate plan and are never sent as engine flags.
func Render(c config.Config, r *budget.Result, target, id string) ([]byte, error) {
	name, err := Engine(target)
	if err != nil {
		return nil, err
	}
	if !modelID.MatchString(id) || len(id) > 200 || name == "vllm" && strings.Contains(id, ":") {
		return nil, fmt.Errorf("supply a single model ID or owner/name, with optional :tag only for Ollama")
	}
	if !r.Passed || r.Engine == nil || r.Engine.ID != name {
		return nil, fmt.Errorf("expected a passing plan for %s", name)
	}
	if c.CPUOffloadGB != 0 || len(c.DeviceWeightFractions) != 0 || c.Engine.LoRAGB != 0 || c.Engine.DraftGB != 0 {
		return nil, fmt.Errorf("no deployment mapping for custom placement, host offload, LoRA or speculative drafts")
	}
	if name == "ollama" {
		if c.GPUCount != 1 || c.Engine.PrefixSharing || c.Engine.AllocationPct != nil || r.KVDtype != "fp16" {
			return nil, fmt.Errorf("Ollama mapping requires one GPU, fp16 KV and no explicit allocation or prefix setting")
		}
		lines := []string{
			fmt.Sprintf("# Ollama %s. Verify the base model uses %s weights.", r.Engine.Version, r.WeightDtype),
			fmt.Sprintf("# Set OLLAMA_NUM_PARALLEL=%d and OLLAMA_KV_CACHE_TYPE=f16 on the server.", r.Concurrency),
			"FROM " + id,
			fmt.Sprintf("PARAMETER num_ctx %d", r.MaxModelLen),
		}
		if r.OutputTokens > 0 {
			lines = append(lines, fmt.Sprintf("PARAMETER num_predict %d", r.OutputTokens))
		}
		return []byte(strings.Join(lines, "\n") + "\n"), nil
	}
	if c.GPUCount > 1 && !c.TensorParallel {
		return nil, fmt.Errorf("multi-GPU generation requires tensor_parallel")
	}
	if r.WeightDtype != r.KVDtype || r.WeightDtype != "bf16" && r.WeightDtype != "fp16" {
		return nil, fmt.Errorf("vLLM mapping requires matching dense fp16 or bf16 weights and KV")
	}
	if c.BlockSize != 8 && c.BlockSize != 16 && c.BlockSize != 32 {
		return nil, fmt.Errorf("supported vLLM block sizes are 8, 16 and 32")
	}
	dtype := "bfloat16"
	if r.WeightDtype == "fp16" {
		dtype = "float16"
	}
	fraction := r.Engine.AllocationPct / 100
	settings := map[string]any{
		"model": id, "dtype": dtype, "kv-cache-dtype": "auto", "block-size": c.BlockSize,
		"max-model-len": r.MaxModelLen, "max-num-seqs": r.Concurrency,
		"tensor-parallel-size": c.GPUCount, "gpu-memory-utilization": fraction,
		"enable-prefix-caching": c.Engine.PrefixSharing,
	}
	var doc any = settings
	if target == "compose" {
		p, ok := budget.LookupPreset(c.GPU)
		if !ok || !(strings.HasPrefix(p.Label, "NVIDIA ") || strings.HasPrefix(p.Label, "AWS ")) {
			return nil, fmt.Errorf("Compose mapping requires a known NVIDIA preset")
		}
		args := []string{"--model", id, "--dtype", dtype, "--kv-cache-dtype", "auto",
			"--block-size", strconv.Itoa(c.BlockSize), "--max-model-len", strconv.Itoa(r.MaxModelLen),
			"--max-num-seqs", strconv.Itoa(r.Concurrency), "--tensor-parallel-size", strconv.Itoa(c.GPUCount),
			"--gpu-memory-utilization", strconv.FormatFloat(fraction, 'f', -1, 64)}
		if c.Engine.PrefixSharing {
			args = append(args, "--enable-prefix-caching")
		} else {
			args = append(args, "--no-enable-prefix-caching")
		}
		devices := []map[string]any{{"driver": "nvidia", "count": c.GPUCount, "capabilities": []string{"gpu"}}}
		service := map[string]any{"image": "vllm/vllm-openai:v" + r.Engine.Version, "command": args, "ports": []string{"127.0.0.1:8000:8000"},
			"deploy": map[string]any{"resources": map[string]any{"reservations": map[string]any{"devices": devices}}}}
		doc = map[string]any{"services": map[string]any{"vllm": service}}
	}
	data, err := yaml.Marshal(doc)
	if err != nil {
		return nil, err
	}
	return append([]byte(fmt.Sprintf("# Review for vLLM %s. Apply output token limits per request.\n", r.Engine.Version)), data...), nil
}

// Validate requires the generated mapping for the exact input plan. It is
// intentionally stricter than a general engine config parser.
func Validate(data, want []byte) error {
	if len(data) == 0 || !bytes.Equal(bytes.ReplaceAll(data, []byte("\r\n"), []byte("\n")), want) {
		return fmt.Errorf("artifact differs from the generated mapping")
	}
	return nil
}
