package budget

import (
	"fmt"
	"math"
	"sort"
	"strings"

	"github.com/Yashraj-Jangra/kvgate/internal/config"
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
	VRAMGiB float64
	Note    string
}

var gpuPresets = map[string]GPUPreset{
	"h100-80gb":    {Name: "h100-80gb", VRAMGiB: 80, Note: "nominal 80 GiB HBM3 (usable ~79.6 GiB after ECC)"},
	"a100-80gb":    {Name: "a100-80gb", VRAMGiB: 80, Note: "nominal 80 GiB HBM2e"},
	"a100-40gb":    {Name: "a100-40gb", VRAMGiB: 40, Note: "nominal 40 GiB HBM2"},
	"l40s-48gb":    {Name: "l40s-48gb", VRAMGiB: 48, Note: "nominal 48 GiB GDDR6"},
	"l4-24gb":      {Name: "l4-24gb", VRAMGiB: 24, Note: "nominal 24 GiB GDDR6 (usable ~22.5 GiB)"},
	"rtx4090-24gb": {Name: "rtx4090-24gb", VRAMGiB: 24, Note: "nominal 24 GiB GDDR6X"},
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
	p, ok := gpuPresets[strings.ToLower(strings.TrimSpace(name))]
	return p, ok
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
	ModelName        string          `json:"model_name"`
	ModelType        string          `json:"model_type,omitempty"`
	AttentionType    string          `json:"attention_type"`
	NumLayers        int             `json:"num_layers"`
	NumKVHeads       int             `json:"num_kv_heads"`
	HeadDim          int             `json:"head_dim"`
	SlidingWindow    int             `json:"sliding_window,omitempty"`
	GPULabel         string          `json:"gpu_label"`
	GPUCount         int             `json:"gpu_count"`
	TotalVRAMGiB     float64         `json:"total_vram_gib"`
	ParamsB          float64         `json:"params_b"`
	ParamsEstimated  bool            `json:"params_estimated"`
	WeightDtype      string          `json:"weight_dtype"`
	KVDtype          string          `json:"kv_dtype"`
	WeightGiB        float64         `json:"weight_gib"`
	KVPerTokenKiB    float64         `json:"kv_per_token_kib"`
	KVPerSeqMiB      float64         `json:"kv_per_seq_mib"`
	KVPerSeqGiB      float64         `json:"kv_per_seq_gib"`
	KVTotalGiB       float64         `json:"kv_total_gib"`
	PromptKVPerSeqMiB float64        `json:"prompt_kv_per_seq_mib,omitempty"`
	OverheadGiB      float64         `json:"overhead_gib"`
	OverheadFixedGiB float64         `json:"overhead_fixed_gib"`
	OverheadPct      float64         `json:"overhead_pct"`
	PeakVRAMGiB      float64         `json:"peak_vram_gib"`
	HeadroomGiB      float64         `json:"headroom_gib"`
	VRAMUsedPct      float64         `json:"vram_used_pct"`
	MaxModelLen      int             `json:"max_model_len"`
	OutputTokens     int             `json:"output_tokens,omitempty"`
	EffectiveSeqLen  int             `json:"effective_seq_len"`
	RoundedSeqLen    int             `json:"rounded_seq_len"`
	BlockSize        int             `json:"block_size"`
	Concurrency      int             `json:"concurrency"`
	MaxSafeConcurr   int             `json:"max_safe_concurrency"`
	Prompt           tokens.Estimate `json:"prompt"`
	RemainingTokens  int             `json:"remaining_user_tokens,omitempty"`
	Passed           bool            `json:"passed"`
	Findings         []Finding       `json:"findings,omitempty"`
	Assumptions      []string        `json:"assumptions"`
}

// DiffResult compares a base budget evaluation against a head evaluation.
type DiffResult struct {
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
	return ((tokenCount + blockSize - 1) / blockSize) * blockSize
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

	var (
		gpuLabel       string
		perGPUVRAMGiB  float64
		assumptions    []string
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
		assumptions = append(assumptions, fmt.Sprintf("GPU preset %s: %s.", preset.Name, preset.Note))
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
	kvElemsPerTokenPerLayer := float64(spec.KVElementsPerTokenPerLayer())
	kvBytesPerTokenFull := float64(spec.KVElementsPerToken()) * kvBPE

	requestedPromptPlusOutput := promptEstimate.Tokens + cfg.OutputTokens
	effectiveSeqLen := maxModelLen
	if requestedPromptPlusOutput > effectiveSeqLen {
		effectiveSeqLen = requestedPromptPlusOutput
	}
	roundedSeqLen := BlockRound(effectiveSeqLen, cfg.BlockSize)

	fullLayers, slidingLayers := spec.FullAndSlidingLayers()
	var kvBytesPerSeq float64
	if slidingLayers > 0 && effectiveSeqLen > spec.SlidingWindow {
		windowRounded := BlockRound(spec.SlidingWindow, cfg.BlockSize)
		kvBytesPerSeq = (float64(fullLayers)*float64(roundedSeqLen) + float64(slidingLayers)*float64(windowRounded)) *
			kvElemsPerTokenPerLayer * kvBPE
		assumptions = append(assumptions,
			fmt.Sprintf("Sliding window (%d tokens, rounded to %d) applied to %d/%d layers.",
				spec.SlidingWindow, windowRounded, slidingLayers, spec.NumHiddenLayers))
	} else {
		kvBytesPerSeq = float64(roundedSeqLen) * kvBytesPerTokenFull
	}

	var promptKVPerSeqMiB float64
	if promptEstimate.Tokens > 0 {
		promptRounded := BlockRound(promptEstimate.Tokens, cfg.BlockSize)
		promptKVBytes := float64(promptRounded) * kvBytesPerTokenFull
		if slidingLayers > 0 && promptEstimate.Tokens > spec.SlidingWindow {
			windowRounded := BlockRound(spec.SlidingWindow, cfg.BlockSize)
			promptKVBytes = (float64(fullLayers)*float64(promptRounded) + float64(slidingLayers)*float64(windowRounded)) *
				kvElemsPerTokenPerLayer * kvBPE
		}
		promptKVPerSeqMiB = promptKVBytes / BytesPerMiB
	}

	kvTotalBytes := kvBytesPerSeq * float64(cfg.Concurrency)

	overheadFixedGiB := *cfg.OverheadGB
	overheadPct := *cfg.OverheadPct
	overheadBytes := overheadFixedGiB*BytesPerGiB + totalVRAMBytes*(overheadPct/100.0)

	peakBytes := weightBytes + kvTotalBytes + overheadBytes
	headroomBytes := totalVRAMBytes - peakBytes
	vramUsedPct := (peakBytes / totalVRAMBytes) * 100.0

	availableForKV := totalVRAMBytes - weightBytes - overheadBytes
	maxSafeConcurr := 0
	if availableForKV > 0 && kvBytesPerSeq > 0 {
		maxSafeConcurr = int(math.Floor(availableForKV / kvBytesPerSeq))
	}

	remainingTokens := 0
	if promptEstimate.Tokens > 0 {
		remainingTokens = maxModelLen - promptEstimate.Tokens
	}

	assumptions = append(assumptions, spec.Warnings...)
	assumptions = append(assumptions,
		"Units: binary GiB (1 GiB = 1024^3 bytes), matching PyTorch/vLLM reporting.",
		fmt.Sprintf("Overhead buffer (%.2f GiB fixed + %.1f%% of VRAM = %.2f GiB) is a rough estimate for CUDA context, activations, and allocator fragmentation.",
			overheadFixedGiB, overheadPct, overheadBytes/BytesPerGiB),
		fmt.Sprintf("KV cache rounds effective sequence length (%d -> %d) up to engine block_size=%d; prefix caching/eviction is not modeled.",
			effectiveSeqLen, roundedSeqLen, cfg.BlockSize),
	)
	if weightDtype == "int4" {
		assumptions = append(assumptions,
			"int4 weights use raw 0.5 bytes/param; group quantization scales/zero-points typically add ~5-15%.")
	}
	if cfg.GPUCount > 1 {
		assumptions = append(assumptions,
			fmt.Sprintf("gpu_count=%d pools VRAM across %d GPUs assuming ideal sharding (tensor-parallel comms/replication overhead not modeled).",
				cfg.GPUCount, cfg.GPUCount))
	}
	if promptEstimate.Source != "" && promptEstimate.Estimated {
		assumptions = append(assumptions, fmt.Sprintf("Prompt tokens (%d): %s.", promptEstimate.Tokens, promptEstimate.Label))
	}

	res := &Result{
		ModelName:         spec.Name,
		ModelType:         spec.ModelType,
		AttentionType:     string(spec.AttentionType),
		NumLayers:         spec.NumHiddenLayers,
		NumKVHeads:        spec.NumKeyValueHeads,
		HeadDim:           spec.HeadDim,
		SlidingWindow:     spec.SlidingWindow,
		GPULabel:          gpuLabel,
		GPUCount:          cfg.GPUCount,
		TotalVRAMGiB:      totalVRAMGiB,
		ParamsB:           paramsB,
		ParamsEstimated:   paramsEstimated,
		WeightDtype:       weightDtype,
		KVDtype:           kvDtype,
		WeightGiB:         weightBytes / BytesPerGiB,
		KVPerTokenKiB:     kvBytesPerTokenFull / 1024.0,
		KVPerSeqMiB:       kvBytesPerSeq / BytesPerMiB,
		KVPerSeqGiB:       kvBytesPerSeq / BytesPerGiB,
		KVTotalGiB:        kvTotalBytes / BytesPerGiB,
		PromptKVPerSeqMiB: promptKVPerSeqMiB,
		OverheadGiB:       overheadBytes / BytesPerGiB,
		OverheadFixedGiB:  overheadFixedGiB,
		OverheadPct:       overheadPct,
		PeakVRAMGiB:       peakBytes / BytesPerGiB,
		HeadroomGiB:       headroomBytes / BytesPerGiB,
		VRAMUsedPct:       vramUsedPct,
		MaxModelLen:       maxModelLen,
		OutputTokens:      cfg.OutputTokens,
		EffectiveSeqLen:   effectiveSeqLen,
		RoundedSeqLen:     roundedSeqLen,
		BlockSize:         cfg.BlockSize,
		Concurrency:       cfg.Concurrency,
		MaxSafeConcurr:    maxSafeConcurr,
		Prompt:            promptEstimate,
		RemainingTokens:   remainingTokens,
		Assumptions:       assumptions,
	}

	// Evaluate gate checks.
	if peakBytes > totalVRAMBytes {
		res.Findings = append(res.Findings, Finding{
			RuleID: "KVG001",
			Message: fmt.Sprintf("peak VRAM %.2f GiB exceeds GPU budget %.2f GiB (over by %.2f GiB)",
				res.PeakVRAMGiB, res.TotalVRAMGiB, (peakBytes-totalVRAMBytes)/BytesPerGiB),
		})
	}
	if cfg.MaxVRAMPct != nil && res.VRAMUsedPct > *cfg.MaxVRAMPct {
		res.Findings = append(res.Findings, Finding{
			RuleID: "KVG002",
			Message: fmt.Sprintf("VRAM utilization %.1f%% exceeds max_vram_pct %.1f%%",
				res.VRAMUsedPct, *cfg.MaxVRAMPct),
		})
	}
	if promptEstimate.Tokens+cfg.OutputTokens > maxModelLen {
		res.Findings = append(res.Findings, Finding{
			RuleID: "KVG003",
			Message: fmt.Sprintf("prompt (%d) + output (%d) = %d tokens exceeds max_model_len (%d)",
				promptEstimate.Tokens, cfg.OutputTokens, promptEstimate.Tokens+cfg.OutputTokens, maxModelLen),
		})
	}
	if cfg.MaxPromptTokens != nil && promptEstimate.Tokens > *cfg.MaxPromptTokens {
		res.Findings = append(res.Findings, Finding{
			RuleID: "KVG004",
			Message: fmt.Sprintf("prompt tokens (%d) exceed max_prompt_tokens (%d)",
				promptEstimate.Tokens, *cfg.MaxPromptTokens),
		})
	}
	if cfg.MinConcurrency != nil && res.MaxSafeConcurr < *cfg.MinConcurrency {
		res.Findings = append(res.Findings, Finding{
			RuleID: "KVG005",
			Message: fmt.Sprintf("max safe concurrency (%d) is below min_concurrency (%d)",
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
		Assumptions:         dedupeStrings(append(append([]string{}, base.Assumptions...), head.Assumptions...)),
	}

	diff.Findings = append(diff.Findings, head.Findings...)
	if maxVRAMDeltaPct != nil && diff.DeltaPeakPct > *maxVRAMDeltaPct {
		diff.Findings = append(diff.Findings, Finding{
			RuleID: "KVG006",
			Message: fmt.Sprintf("peak VRAM increased by %+.2f%% (%+.2f GiB), exceeding max_vram_delta_pct %.2f%%",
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

func dedupeStrings(items []string) []string {
	seen := make(map[string]struct{}, len(items))
	out := make([]string, 0, len(items))
	for _, item := range items {
		if _, ok := seen[item]; ok {
			continue
		}
		seen[item] = struct{}{}
		out = append(out, item)
	}
	return out
}
