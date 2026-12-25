package budget

import (
	"fmt"
	"math"
	"sort"
	"strings"

	"github.com/Yashraj-Jangra/kvgate/internal/config"
	"github.com/Yashraj-Jangra/kvgate/internal/engine"
	"github.com/Yashraj-Jangra/kvgate/internal/model"
	"github.com/Yashraj-Jangra/kvgate/internal/tokens"
)

const (
	BytesPerMiB = 1024.0 * 1024.0
	BytesPerGiB = 1024.0 * 1024.0 * 1024.0
)

// GPUPreset defines a named GPU VRAM budget in binary GiB.
type GPUPreset struct {
	Name    string
	Label   string
	VRAMGiB float64
	Note    string
}

// Product labels and nominal planning budgets. Sources and units are in
// docs/compatibility.md. Use vram_gb to supply measured usable capacity.
var gpuPresets = []GPUPreset{
	{"h100-80gb", "NVIDIA H100", 80, "HBM3"},
	{"h200-141gb", "NVIDIA H200", 141, "HBM3e"},
	{"a100-80gb", "NVIDIA A100", 80, "HBM2e"},
	{"a100-40gb", "NVIDIA A100", 40, "HBM2"},
	{"l40s-48gb", "NVIDIA L40S", 48, "GDDR6"},
	{"l4-24gb", "NVIDIA L4", 24, "GDDR6"},
	{"t4-16gb", "NVIDIA T4", 16, "GDDR6"},
	{"rtx3060-12gb", "NVIDIA RTX 3060", 12, "GDDR6"},
	{"rtx3090-24gb", "NVIDIA RTX 3090", 24, "GDDR6X"},
	{"rtx4060-8gb", "NVIDIA RTX 4060", 8, "GDDR6"},
	{"rtx4090-24gb", "NVIDIA RTX 4090", 24, "GDDR6X"},
	{"rtx5070-12gb", "NVIDIA RTX 5070", 12, "GDDR7"},
	{"rtx5080-16gb", "NVIDIA RTX 5080", 16, "GDDR7"},
	{"rtx5090-32gb", "NVIDIA RTX 5090", 32, "GDDR7"},
	{"rtxpro6000-96gb", "NVIDIA RTX PRO 6000", 96, "Blackwell Server Edition GDDR7"},
	{"mi300x-192gb", "AMD MI300X", 192, "HBM3"},
	{"mi325x-256gb", "AMD MI325X", 256, "HBM3e"},
	{"mi350x-288gb", "AMD MI350X", 288, "HBM3e"},
	{"mi355x-288gb", "AMD MI355X", 288, "HBM3e"},
	{"gaudi3-128gb", "Intel Gaudi 3", 128, "HBM"},
	{"apple-m4-32gb", "Apple M4 Mac mini", 32, "Unified memory shared with the OS. Supply usable vram_gb."},
	{"aws-g5.xlarge", "AWS g5.xlarge", 24, "One NVIDIA A10G per instance"},
}

var weightDtypeBytes = map[string]float64{
	"fp32": 4.0,
	"fp16": 2.0,
	"bf16": 2.0,
	"fp8":  1.0,
	"int8": 1.0,
	"int4": 0.5,
}

var kvDtypeBytes = map[string]float64{
	"fp16": 2.0,
	"bf16": 2.0,
	"fp8":  1.0,
	"int8": 1.0,
}

// ListPresets returns all built-in GPU presets sorted by name.
func ListPresets() []GPUPreset {
	out := make([]GPUPreset, 0, len(gpuPresets))
	for _, p := range gpuPresets {
		out = append(out, p)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

// LookupPreset resolves a named GPU preset case-insensitively.
func LookupPreset(name string) (GPUPreset, bool) {
	name = strings.ToLower(strings.TrimSpace(name))
	for _, p := range gpuPresets {
		if name == p.Name {
			return p, true
		}
	}
	return GPUPreset{}, false
}

// NormalizeDtype canonicalizes common Hugging Face / PyTorch dtype aliases.
func NormalizeDtype(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "float32", "torch.float32", "fp32":
		return "fp32"
	case "float16", "torch.float16", "fp16", "half":
		return "fp16"
	case "bfloat16", "torch.bfloat16", "bf16":
		return "bf16"
	case "fp8", "float8_e4m3fn", "float8_e5m2", "fp8_e4m3fn", "fp8_e5m2":
		return "fp8"
	case "int8", "q8", "w8":
		return "int8"
	case "int4", "q4", "w4", "awq", "gptq":
		return "int4"
	default:
		return strings.ToLower(strings.TrimSpace(raw))
	}
}

// Finding represents a single budget or regression gate violation.
type Finding struct {
	RuleID  string `json:"rule_id"`
	Message string `json:"message"`
}

// Result contains the full deterministic VRAM breakdown and gate verdict for a
// single configuration.
type Result struct {
	Engine             *engine.Profile `json:"engine,omitempty"`
	ConfiguredDeltaPct *float64        `json:"configured_delta_pct,omitempty"`
	Devices            []Device        `json:"devices"`
	Hottest            Device          `json:"hottest_device"`
	CPUWeightGiB       float64         `json:"cpu_weight_gib"`
	PeakLowGiB         float64         `json:"peak_low_gib"`
	PeakHighGiB        float64         `json:"peak_high_gib"`
	Inputs             []Input         `json:"inputs"`
	Checkpoint         *model.Payload  `json:"checkpoint,omitempty"`
	ModelName          string          `json:"model_name"`
	ModelType          string          `json:"model_type,omitempty"`
	AttentionType      string          `json:"attention_type"`
	NumLayers          int             `json:"num_layers"`
	NumKVHeads         int             `json:"num_kv_heads"`
	HeadDim            int             `json:"head_dim"`
	SlidingWindow      int             `json:"sliding_window,omitempty"`
	FullLayers         int             `json:"full_layers"`
	SlidingLayers      int             `json:"sliding_layers"`
	TensorParallel     bool            `json:"tensor_parallel"`
	KVReplication      int             `json:"kv_replication"`
	ExpertCount        int             `json:"expert_count,omitempty"`
	ExpertLayers       int             `json:"expert_layers,omitempty"`
	GPULabel           string          `json:"gpu_label"`
	GPUCount           int             `json:"gpu_count"`
	TotalVRAMGiB       float64         `json:"total_vram_gib"`
	ParamsB            float64         `json:"params_b"`
	ParamsEstimated    bool            `json:"params_estimated"`
	WeightDtype        string          `json:"weight_dtype"`
	KVDtype            string          `json:"kv_dtype"`
	WeightGiB          float64         `json:"weight_gib"`
	KVPerTokenKiB      float64         `json:"kv_per_token_kib"`
	KVPerSeqMiB        float64         `json:"kv_per_seq_mib"`
	KVPerSeqGiB        float64         `json:"kv_per_seq_gib"`
	KVTotalGiB         float64         `json:"kv_total_gib"`
	PromptKVPerSeqMiB  float64         `json:"prompt_kv_per_seq_mib,omitempty"`
	OverheadGiB        float64         `json:"overhead_gib"`
	OverheadFixedGiB   float64         `json:"overhead_fixed_gib"`
	OverheadPct        float64         `json:"overhead_pct"`
	PeakVRAMGiB        float64         `json:"peak_vram_gib"`
	HeadroomGiB        float64         `json:"headroom_gib"`
	VRAMUsedPct        float64         `json:"vram_used_pct"`
	MaxModelLen        int             `json:"max_model_len"`
	OutputTokens       int             `json:"output_tokens"`
	EffectiveSeqLen    int             `json:"effective_seq_len"`
	RoundedSeqLen      int             `json:"rounded_seq_len"`
	BlockSize          int             `json:"block_size"`
	Concurrency        int             `json:"concurrency"`
	MaxSafeConcurr     int             `json:"max_safe_concurrency"`
	Prompt             tokens.Estimate `json:"prompt"`
	RemainingTokens    int             `json:"remaining_user_tokens"`
	Passed             bool            `json:"passed"`
	Findings           []Finding       `json:"findings,omitempty"`
	Assumptions        []string        `json:"assumptions"`
}

// DiffResult compares a base budget evaluation against a head evaluation.
type DiffResult struct {
	ThresholdSource     string    `json:"threshold_source"`
	Base                Result    `json:"base"`
	Head                Result    `json:"head"`
	DeltaPeakGiB        float64   `json:"delta_peak_gib"`
	DeltaPeakPct        float64   `json:"delta_peak_pct"`
	DeltaVRAMUsedPts    float64   `json:"delta_vram_used_pts"`
	DeltaWeightGiB      float64   `json:"delta_weight_gib"`
	DeltaKVPerSeqMiB    float64   `json:"delta_kv_per_seq_mib"`
	DeltaKVTotalGiB     float64   `json:"delta_kv_total_gib"`
	DeltaMaxConcurrency int       `json:"delta_max_concurrency"`
	DeltaPromptTokens   int       `json:"delta_prompt_tokens"`
	MaxVRAMDeltaPct     *float64  `json:"max_vram_delta_pct,omitempty"`
	Passed              bool      `json:"passed"`
	Findings            []Finding `json:"findings,omitempty"`
	Assumptions         []string  `json:"assumptions"`
}

// BlockRound rounds tokens up to the nearest multiple of blockSize.
func BlockRound(tokenCount, blockSize int) int {
	if tokenCount <= 0 {
		return 0
	}
	if blockSize <= 1 {
		return tokenCount
	}
	padding := (blockSize - tokenCount%blockSize) % blockSize
	if tokenCount > math.MaxInt-padding {
		return 0
	}
	return tokenCount + padding
}

// Evaluate computes the deterministic VRAM and KV-cache budget for cfg, spec,
// and promptEstimate.
func Evaluate(cfg *config.Config, spec *model.Spec, promptEstimate tokens.Estimate) (*Result, error) {
	if cfg == nil {
		return nil, fmt.Errorf("config is nil")
	}
	if spec == nil {
		return nil, fmt.Errorf("model spec is nil")
	}
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	if cfg.OverheadGB == nil || cfg.OverheadPct == nil {
		return nil, fmt.Errorf("missing overhead settings")
	}
	if promptEstimate.Tokens < 0 || promptEstimate.Tokens > math.MaxInt-cfg.OutputTokens {
		return nil, fmt.Errorf("invalid prompt plus output length")
	}

	var (
		gpuLabel      string
		perGPUVRAMGiB float64
		assumptions   []string
	)
	if cfg.VRAMGB != nil {
		perGPUVRAMGiB = *cfg.VRAMGB
		gpuLabel = fmt.Sprintf("custom-%.1fgb", perGPUVRAMGiB)
		if cfg.GPU != "" {
			gpuLabel = fmt.Sprintf("%s (custom %.1f GiB)", cfg.GPU, perGPUVRAMGiB)
		}
	} else {
		preset, ok := LookupPreset(cfg.GPU)
		if !ok {
			return nil, fmt.Errorf("unknown gpu preset %q (use one of: %s, or set vram_gb)",
				cfg.GPU, strings.Join(presetNames(), ", "))
		}
		perGPUVRAMGiB = preset.VRAMGiB
		gpuLabel = preset.Name
		assumptions = append(assumptions, fmt.Sprintf("GPU preset %s: %s, nominal %.0f GiB budget (%s). Set vram_gb for measured usable capacity.", preset.Name, preset.Label, preset.VRAMGiB, preset.Note))
	}

	weightDtype := NormalizeDtype(cfg.WeightDtype)
	weightBPP, ok := weightDtypeBytes[weightDtype]
	if !ok {
		return nil, fmt.Errorf("unsupported weight_dtype %q (supported: fp32, fp16, bf16, fp8, int8, int4)", cfg.WeightDtype)
	}

	kvDtype := NormalizeDtype(cfg.KVDtype)
	kvBPE, ok := kvDtypeBytes[kvDtype]
	if !ok {
		return nil, fmt.Errorf("unsupported kv_dtype %q (supported: fp16, bf16, fp8, int8)", cfg.KVDtype)
	}

	var (
		paramsB         float64
		paramsEstimated bool
	)
	if cfg.ParamsB != nil {
		paramsB = *cfg.ParamsB
	} else {
		est, ok, note := spec.EstimateParamsBillions()
		if !ok {
			return nil, fmt.Errorf("cannot determine model parameter count: %s", note)
		}
		paramsB = est
		paramsEstimated = true
		assumptions = append(assumptions, fmt.Sprintf("Parameter count: %.2fB (%s).", paramsB, note))
	}

	maxModelLen := cfg.MaxModelLen
	if maxModelLen == 0 {
		if spec.MaxPositionEmbeddings > 0 {
			maxModelLen = spec.MaxPositionEmbeddings
			assumptions = append(assumptions,
				fmt.Sprintf("max_model_len omitted; defaulted to model max_position_embeddings (%d).", maxModelLen))
		} else {
			return nil, fmt.Errorf("max_model_len is required (model config does not define max_position_embeddings)")
		}
	}
	if spec.MaxPositionEmbeddings > 0 && maxModelLen > spec.MaxPositionEmbeddings {
		assumptions = append(assumptions,
			fmt.Sprintf("Warning: max_model_len (%d) exceeds model max_position_embeddings (%d).",
				maxModelLen, spec.MaxPositionEmbeddings))
	}

	totalVRAMGiB := perGPUVRAMGiB * float64(cfg.GPUCount)
	totalVRAMBytes := totalVRAMGiB * BytesPerGiB

	weightBytes := paramsB * 1e9 * weightBPP
	if cfg.QuantGroupSize != 0 {
		if weightDtype != "int4" && weightDtype != "int8" {
			return nil, fmt.Errorf("quant_group_size requires int4 or int8 weights")
		}
		count := math.Round(paramsB * 1e9)
		if count < 1 || count > 1<<53 {
			return nil, fmt.Errorf("parameter count outside supported quantization range")
		}
		group := float64(cfg.QuantGroupSize)
		groups := math.Ceil(count / group)
		packed := math.Ceil(group * weightBPP)
		weightBytes = groups * (packed + float64(cfg.QuantScaleBytes+cfg.QuantZeroBytes))
		assumptions = append(assumptions, fmt.Sprintf("Assumed flat packing of %.0f parameters in %.0f groups of %d, each %.0f packed bytes + %d scale bytes + %d zero-point bytes. Last group padded. Per-tensor padding and mixed layers excluded.", count, groups, cfg.QuantGroupSize, packed, cfg.QuantScaleBytes, cfg.QuantZeroBytes))
	}
	replicas := 1
	if cfg.TensorParallel {
		width := cfg.GPUCount
		if spec.NumAttentionHeads%width != 0 {
			return nil, fmt.Errorf("tensor_parallel requires %d attention heads divisible by gpu_count (%d)", spec.NumAttentionHeads, width)
		}
		heads := spec.NumKeyValueHeads
		if spec.AttentionType == model.AttentionMLA {
			heads = 1
		}
		if heads < 1 || max(heads, width)%min(heads, width) != 0 {
			return nil, fmt.Errorf("cannot evenly split or replicate %d KV heads across %d devices", heads, width)
		}
		replicas = max(1, width/heads)
		assumptions = append(assumptions, fmt.Sprintf("One tensor-parallel group of %d devices, KV replication factor %d. Reserve collective and replicated weight memory in the overhead buffer.", width, replicas))
	}
	layerBytes := float64(spec.KVElementsPerTokenPerLayer()) * float64(replicas) * kvBPE
	kvBytesPerTokenFull := float64(spec.NumHiddenLayers) * layerBytes

	requestedPromptPlusOutput := promptEstimate.Tokens + cfg.OutputTokens
	effectiveSeqLen := maxModelLen
	if requestedPromptPlusOutput > effectiveSeqLen {
		effectiveSeqLen = requestedPromptPlusOutput
	}
	roundedSeqLen := BlockRound(effectiveSeqLen, cfg.BlockSize)
	if roundedSeqLen == 0 {
		return nil, fmt.Errorf("sequence length too large for block rounding")
	}

	fullLayers, slidingLayers := spec.FullAndSlidingLayers()
	profile, err := cfg.Engine.Resolve()
	if err != nil {
		return nil, err
	}
	if profile.ID != "" {
		assumptions = append(assumptions, fmt.Sprintf("Engine %s %s (%s), full context reserved. Allocation cap %g%% per device. Prefix sharing %t, no assumed savings. Additional aggregate GiB for communication %g, draft model %g and LoRA pool %g. Runtime compatibility is unverified.", profile.ID, profile.Version, profile.Cache, profile.AllocationPct, cfg.Engine.PrefixSharing, cfg.Engine.CommunicationGB, cfg.Engine.DraftGB, cfg.Engine.LoRAGB))
	}
	if (cfg.FullKVCache || profile.ID != "") && slidingLayers > 0 {
		fullLayers, slidingLayers = spec.NumHiddenLayers, 0
		assumptions = append(assumptions, "Full cache policy reserves the entire sequence for all windowed layers.")
	}
	bytesFor := func(n int) float64 {
		full := float64(fullLayers) * float64(BlockRound(n, cfg.BlockSize))
		window := float64(slidingLayers) * float64(BlockRound(min(n, spec.SlidingWindow), cfg.BlockSize))
		return (full + window) * layerBytes
	}
	kvBytesPerSeq := bytesFor(effectiveSeqLen)
	promptKVPerSeqMiB := bytesFor(promptEstimate.Tokens) / BytesPerMiB
	if slidingLayers > 0 && effectiveSeqLen > spec.SlidingWindow {
		windowRounded := BlockRound(spec.SlidingWindow, cfg.BlockSize)
		assumptions = append(assumptions,
			fmt.Sprintf("Sliding window (%d tokens, rounded to %d) applied to %d/%d layers.",
				spec.SlidingWindow, windowRounded, slidingLayers, spec.NumHiddenLayers))
	}

	kvTotalBytes := kvBytesPerSeq * float64(cfg.Concurrency)

	overheadFixedGiB := *cfg.OverheadGB
	overheadPct := *cfg.OverheadPct
	overheadBytes := overheadFixedGiB*BytesPerGiB + totalVRAMBytes*(overheadPct/100.0)
	overheadBytes += cfg.Engine.Extra() * BytesPerGiB
	global := overheadBytes / BytesPerGiB
	for _, buffer := range cfg.DeviceOverheadGB {
		overheadBytes += buffer * BytesPerGiB
	}
	if weightBytes <= 0 {
		return nil, fmt.Errorf("invalid weight size")
	}
	if cfg.CPUOffloadGB*BytesPerGiB > weightBytes {
		return nil, ErrOffload
	}
	weightBytes -= cfg.CPUOffloadGB * BytesPerGiB

	peakBytes := weightBytes + kvTotalBytes + overheadBytes
	headroomBytes := totalVRAMBytes - peakBytes
	vramUsedPct := (peakBytes / totalVRAMBytes) * 100.0
	if !(kvBytesPerSeq > 0 && weightBytes >= 0 && totalVRAMBytes > 0) ||
		math.IsInf(totalVRAMBytes, 0) || math.IsInf(peakBytes, 0) || math.IsInf(vramUsedPct, 0) || math.IsNaN(vramUsedPct) {
		return nil, fmt.Errorf("memory calculation outside supported range")
	}

	availableForKV := totalVRAMBytes - weightBytes - overheadBytes
	maxSafeConcurr := 0
	if availableForKV > 0 && kvBytesPerSeq > 0 {
		if availableForKV/kvBytesPerSeq >= float64(math.MaxInt) {
			return nil, fmt.Errorf("concurrency outside supported range")
		}
		maxSafeConcurr = int(math.Floor(availableForKV / kvBytesPerSeq))
	}

	remainingTokens := max(0, maxModelLen-requestedPromptPlusOutput)

	assumptions = append(assumptions, spec.Warnings...)
	assumptions = append(assumptions,
		"Units: binary GiB (1 GiB = 1024^3 bytes), matching PyTorch/vLLM reporting.",
		fmt.Sprintf("Overhead buffer (%.2f GiB fixed + %.1f%% of VRAM + engine and per-device buffers = %.2f GiB) is a rough estimate for device context, activations, and allocator fragmentation.",
			overheadFixedGiB, overheadPct, overheadBytes/BytesPerGiB),
		fmt.Sprintf("KV cache rounds effective sequence length (%d -> %d) up to engine block_size=%d; prefix caching/eviction is not modeled.",
			effectiveSeqLen, roundedSeqLen, cfg.BlockSize),
	)
	if weightDtype == "int4" && cfg.QuantGroupSize == 0 {
		assumptions = append(assumptions,
			"int4 weights use raw 0.5 bytes/param. The estimate excludes scales, zero points and unquantized layers.")
	}
	if cfg.GPUCount > 1 && !cfg.TensorParallel {
		assumptions = append(assumptions,
			fmt.Sprintf("gpu_count=%d pools VRAM across %d GPUs assuming evenly divided KV (tensor-parallel comms/replication overhead not modeled).",
				cfg.GPUCount, cfg.GPUCount))
	}

	res := &Result{
		ConfiguredDeltaPct: cfg.MaxVRAMDeltaPct,
		CPUWeightGiB:       cfg.CPUOffloadGB,
		ModelName:          spec.Name,
		ModelType:          spec.ModelType,
		AttentionType:      string(spec.AttentionType),
		NumLayers:          spec.NumHiddenLayers,
		NumKVHeads:         spec.NumKeyValueHeads,
		HeadDim:            spec.HeadDim,
		SlidingWindow:      spec.SlidingWindow,
		FullLayers:         fullLayers,
		SlidingLayers:      slidingLayers,
		TensorParallel:     cfg.TensorParallel,
		KVReplication:      replicas,
		ExpertCount:        spec.ExpertCount,
		ExpertLayers:       spec.ExpertLayers,
		GPULabel:           gpuLabel,
		GPUCount:           cfg.GPUCount,
		TotalVRAMGiB:       totalVRAMGiB,
		ParamsB:            paramsB,
		ParamsEstimated:    paramsEstimated,
		WeightDtype:        weightDtype,
		KVDtype:            kvDtype,
		WeightGiB:          weightBytes / BytesPerGiB,
		KVPerTokenKiB:      kvBytesPerTokenFull / 1024.0,
		KVPerSeqMiB:        kvBytesPerSeq / BytesPerMiB,
		KVPerSeqGiB:        kvBytesPerSeq / BytesPerGiB,
		KVTotalGiB:         kvTotalBytes / BytesPerGiB,
		PromptKVPerSeqMiB:  promptKVPerSeqMiB,
		OverheadGiB:        overheadBytes / BytesPerGiB,
		OverheadFixedGiB:   overheadFixedGiB,
		OverheadPct:        overheadPct,
		PeakVRAMGiB:        peakBytes / BytesPerGiB,
		HeadroomGiB:        headroomBytes / BytesPerGiB,
		VRAMUsedPct:        vramUsedPct,
		MaxModelLen:        maxModelLen,
		OutputTokens:       cfg.OutputTokens,
		EffectiveSeqLen:    effectiveSeqLen,
		RoundedSeqLen:      roundedSeqLen,
		BlockSize:          cfg.BlockSize,
		Concurrency:        cfg.Concurrency,
		MaxSafeConcurr:     maxSafeConcurr,
		Prompt:             promptEstimate,
		RemainingTokens:    remainingTokens,
		Assumptions:        assumptions,
	}

	res.trace(cfg, spec, weightBPP, kvBPE)
	// Evaluate gate checks.
	if err := res.allocate(cfg, global); err != nil {
		return nil, err
	}
	device := res.Hottest
	if profile.ID != "" {
		res.Engine = &profile
		res.Inputs = append(res.Inputs, Input{"engine", "declared", profile.ID + " " + profile.Version, "", profile.Source}, Input{"engine reserves", "assumed", fmt.Sprint(cfg.Engine.Extra()), "GiB", "communication + draft + LoRA"})
		if profile.AllocationPct < 100 && device.UsedPct > profile.AllocationPct {
			res.Findings = append(res.Findings, Finding{"KVG008", fmt.Sprintf("GPU %d utilization %.3f%% exceeds %s allocation %g%%. Reduce context or concurrency.", device.Index, device.UsedPct, profile.ID, profile.AllocationPct)})
		}
	}
	if device.PeakGiB > device.CapacityGiB || peakBytes > totalVRAMBytes {
		res.Findings = append(res.Findings, Finding{RuleID: "KVG001", Message: fmt.Sprintf("GPU %d peak VRAM %.4f GiB exceeds GPU budget %.4f GiB (over by %.4f GiB). Reduce concurrency or rebalance weights.", device.Index, device.PeakGiB, device.CapacityGiB, max(0, device.PeakGiB-device.CapacityGiB))})
	}
	if cfg.MaxVRAMPct != nil && device.UsedPct > *cfg.MaxVRAMPct {
		res.Findings = append(res.Findings, Finding{RuleID: "KVG002", Message: fmt.Sprintf("GPU %d VRAM utilization %.3f%% exceeds max_vram_pct %g%%. Reduce allocations or use a larger device.", device.Index, device.UsedPct, *cfg.MaxVRAMPct)})
	}
	if promptEstimate.Tokens+cfg.OutputTokens > maxModelLen {
		res.Findings = append(res.Findings, Finding{
			RuleID: "KVG003",
			Message: fmt.Sprintf("prompt (%d) + output (%d) = %d tokens exceeds max_model_len (%d). Shorten the prompt or output reserve.",
				promptEstimate.Tokens, cfg.OutputTokens, promptEstimate.Tokens+cfg.OutputTokens, maxModelLen),
		})
	}
	if cfg.MaxPromptTokens != nil && promptEstimate.Tokens > *cfg.MaxPromptTokens {
		res.Findings = append(res.Findings, Finding{
			RuleID: "KVG004",
			Message: fmt.Sprintf("prompt tokens (%d) exceed max_prompt_tokens (%d). Trim the prompt or tool schemas.",
				promptEstimate.Tokens, *cfg.MaxPromptTokens),
		})
	}
	if cfg.MinConcurrency != nil && res.MaxSafeConcurr < *cfg.MinConcurrency {
		res.Findings = append(res.Findings, Finding{
			RuleID: "KVG005",
			Message: fmt.Sprintf("max safe concurrency (%d) is below min_concurrency (%d). Reduce the context reservation or use more memory.",
				res.MaxSafeConcurr, *cfg.MinConcurrency),
		})
	}

	res.Passed = len(res.Findings) == 0
	return res, nil
}

// Diff compares base and head evaluation results and checks optional
// max_vram_delta_pct regression threshold.
func Diff(base, head *Result, maxVRAMDeltaPct *float64) (*DiffResult, error) {
	if base == nil || head == nil {
		return nil, fmt.Errorf("base and head results must not be nil")
	}

	deltaPeakGiB := head.PeakVRAMGiB - base.PeakVRAMGiB
	deltaPeakPct := 0.0
	if base.PeakVRAMGiB > 0 {
		deltaPeakPct = (deltaPeakGiB / base.PeakVRAMGiB) * 100.0
	}

	if maxVRAMDeltaPct != nil && (!(*maxVRAMDeltaPct >= 0) || math.IsInf(*maxVRAMDeltaPct, 0)) {
		return nil, fmt.Errorf("max_vram_delta_pct must be finite and nonnegative")
	}
	if math.IsInf(deltaPeakPct, 0) || math.IsNaN(deltaPeakPct) || math.IsInf(deltaPeakGiB, 0) || math.IsNaN(deltaPeakGiB) {
		return nil, fmt.Errorf("peak delta outside supported range")
	}
	diff := &DiffResult{
		Base:                *base,
		Head:                *head,
		DeltaPeakGiB:        deltaPeakGiB,
		DeltaPeakPct:        deltaPeakPct,
		DeltaVRAMUsedPts:    head.VRAMUsedPct - base.VRAMUsedPct,
		DeltaWeightGiB:      head.WeightGiB - base.WeightGiB,
		DeltaKVPerSeqMiB:    head.KVPerSeqMiB - base.KVPerSeqMiB,
		DeltaKVTotalGiB:     head.KVTotalGiB - base.KVTotalGiB,
		DeltaMaxConcurrency: head.MaxSafeConcurr - base.MaxSafeConcurr,
		DeltaPromptTokens:   head.Prompt.Tokens - base.Prompt.Tokens,
		MaxVRAMDeltaPct:     maxVRAMDeltaPct,
		ThresholdSource:     "unset",
	}
	for _, note := range base.Assumptions {
		diff.Assumptions = append(diff.Assumptions, "Base: "+note)
	}
	for _, note := range head.Assumptions {
		diff.Assumptions = append(diff.Assumptions, "Head: "+note)
	}
	for _, f := range base.Findings {
		diff.Assumptions = append(diff.Assumptions, fmt.Sprintf("Baseline only [%s] %s", f.RuleID, f.Message))
	}
	if maxVRAMDeltaPct != nil {
		diff.ThresholdSource = "argument"
		if head.ConfiguredDeltaPct != nil && *head.ConfiguredDeltaPct == *maxVRAMDeltaPct {
			diff.ThresholdSource = "head"
		} else if base.ConfiguredDeltaPct != nil && *base.ConfiguredDeltaPct == *maxVRAMDeltaPct {
			diff.ThresholdSource = "base"
		}
		diff.Assumptions = append(diff.Assumptions, fmt.Sprintf("Applied max_vram_delta_pct %g%% from %s.", *maxVRAMDeltaPct, diff.ThresholdSource))
		if base.ConfiguredDeltaPct != nil && head.ConfiguredDeltaPct != nil && *base.ConfiguredDeltaPct != *head.ConfiguredDeltaPct {
			diff.Assumptions = append(diff.Assumptions, fmt.Sprintf("Regression threshold changed from %g%% to %g%%.", *base.ConfiguredDeltaPct, *head.ConfiguredDeltaPct))
		}
	}
	if diff.DeltaPromptTokens != 0 && deltaPeakGiB == 0 {
		diff.Assumptions = append(diff.Assumptions, "Prompt tokens changed with no peak change. KV reserves at least max_model_len.")
	}

	diff.Findings = append(diff.Findings, head.Findings...)
	if maxVRAMDeltaPct != nil && diff.DeltaPeakPct > *maxVRAMDeltaPct {
		diff.Findings = append(diff.Findings, Finding{
			RuleID: "KVG006",
			Message: fmt.Sprintf("peak VRAM increased by %+.2f%% (%+.2f GiB), exceeding max_vram_delta_pct %g%%. Compare weights and KV reservations with the baseline.",
				diff.DeltaPeakPct, diff.DeltaPeakGiB, *maxVRAMDeltaPct),
		})
	}
	diff.Passed = len(diff.Findings) == 0
	return diff, nil
}

func presetNames() []string {
	presets := ListPresets()
	names := make([]string, 0, len(presets))
	for _, p := range presets {
		names = append(names, p.Name)
	}
	return names
}
