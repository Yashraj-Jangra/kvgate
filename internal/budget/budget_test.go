package budget

import (
	"math"
	"path/filepath"
	"testing"

	"github.com/Yashraj-Jangra/kvgate/internal/config"
	"github.com/Yashraj-Jangra/kvgate/internal/model"
	"github.com/Yashraj-Jangra/kvgate/internal/tokens"
)

func floatPtr(v float64) *float64 { return &v }
func intPtr(v int) *int           { return &v }

func TestInvalidSequenceArithmetic(t *testing.T) {
	spec, err := model.LoadFile(filepath.Join("..", "..", "testdata", "llama3-8b.json"))
	if err != nil {
		t.Fatal(err)
	}
	cfg := &config.Config{MaxModelLen: math.MaxInt}
	cfg.ApplyDefaults()
	if _, err := Evaluate(cfg, spec, tokens.Estimate{}); err == nil {
		t.Error("accepted block rounding overflow")
	}
	cfg.MaxModelLen = 8192
	cfg.OutputTokens = 1
	if _, err := Evaluate(cfg, spec, tokens.Estimate{Tokens: math.MaxInt}); err == nil {
		t.Error("accepted token overflow")
	}
}

func TestBlockRound(t *testing.T) {
	cases := []struct {
		tokens, block, want int
	}{
		{0, 16, 0},
		{1, 16, 16},
		{16, 16, 16},
		{17, 16, 32},
		{8193, 16, 8208},
		{10, 1, 10},
	}
	for _, tc := range cases {
		if got := BlockRound(tc.tokens, tc.block); got != tc.want {
			t.Errorf("BlockRound(%d, %d) = %d, want %d", tc.tokens, tc.block, got, tc.want)
		}
	}
}

func TestEvaluateLlama3KVAndWeights(t *testing.T) {
	spec, err := model.LoadFile(filepath.Join("..", "..", "testdata", "llama3-8b.json"))
	if err != nil {
		t.Fatalf("load llama3-8b: %v", err)
	}
	cfg := &config.Config{
		GPU:         "h100-80gb",
		GPUCount:    1,
		ParamsB:     floatPtr(8.0),
		WeightDtype: "bf16",
		KVDtype:     "bf16",
		MaxModelLen: 8192,
		BlockSize:   16,
		Concurrency: 16,
		OverheadGB:  floatPtr(2.5),
		OverheadPct: floatPtr(0),
	}

	res, err := Evaluate(cfg, spec, tokens.Estimate{})
	if err != nil {
		t.Fatalf("Evaluate error: %v", err)
	}
	// Llama-3-8B bf16 KV = 32*8*256*2 = 131072 bytes/token = 128 KiB/token -> 1.00 GiB per 8192-tok seq.
	if math.Abs(res.KVPerTokenKiB-128.0) > 1e-6 {
		t.Errorf("KVPerTokenKiB = %.4f, want 128.0", res.KVPerTokenKiB)
	}
	if math.Abs(res.KVPerSeqGiB-1.0) > 1e-6 {
		t.Errorf("KVPerSeqGiB = %.6f, want 1.0", res.KVPerSeqGiB)
	}
	if math.Abs(res.KVTotalGiB-16.0) > 1e-6 {
		t.Errorf("KVTotalGiB = %.6f, want 16.0", res.KVTotalGiB)
	}
	wantWeightGiB := (8.0 * 1e9 * 2.0) / BytesPerGiB
	if math.Abs(res.WeightGiB-wantWeightGiB) > 1e-6 {
		t.Errorf("WeightGiB = %.6f, want %.6f", res.WeightGiB, wantWeightGiB)
	}
	if !res.Passed {
		t.Errorf("expected pass on H100 80GB, got findings: %+v", res.Findings)
	}
	// Available KV = 80 - 14.901 - 2.5 = 62.598 -> 62 sequences.
	if res.MaxSafeConcurr != 62 {
		t.Errorf("MaxSafeConcurr = %d, want 62", res.MaxSafeConcurr)
	}
}

func TestEvaluateMLAAndBlockRounding(t *testing.T) {
	spec, err := model.LoadFile(filepath.Join("..", "..", "testdata", "deepseek-v3-mla.json"))
	if err != nil {
		t.Fatalf("load deepseek-v3: %v", err)
	}
	cfg := &config.Config{
		GPU:         "h100-80gb",
		GPUCount:    8,
		ParamsB:     floatPtr(671.0),
		WeightDtype: "fp8",
		KVDtype:     "bf16",
		MaxModelLen: 4097, // rounds up to 4112 at block_size=16
		BlockSize:   16,
		Concurrency: 1,
		OverheadGB:  floatPtr(4.0),
		OverheadPct: floatPtr(0),
	}
	res, err := Evaluate(cfg, spec, tokens.Estimate{})
	if err != nil {
		t.Fatalf("Evaluate error: %v", err)
	}
	if res.RoundedSeqLen != 4112 {
		t.Errorf("RoundedSeqLen = %d, want 4112", res.RoundedSeqLen)
	}
	// 61 layers * (512 + 64) * 2 bytes = 70272 bytes/token = 68.625 KiB/token.
	wantKiB := float64(61*576*2) / 1024.0
	if math.Abs(res.KVPerTokenKiB-wantKiB) > 1e-6 {
		t.Errorf("KVPerTokenKiB = %.4f, want %.4f", res.KVPerTokenKiB, wantKiB)
	}
	if !res.Passed {
		t.Errorf("expected 8xH100 FP8 DeepSeek-V3 to pass at conc=1, got %+v", res.Findings)
	}
}

func TestEvaluateSlidingWindow(t *testing.T) {
	raw := []byte(`{
		"model_type": "swa-test",
		"num_hidden_layers": 10,
		"hidden_size": 1024,
		"num_attention_heads": 8,
		"num_key_value_heads": 8,
		"sliding_window": 1024,
		"max_window_layers": 2
	}`)
	spec, err := model.Parse(raw)
	if err != nil {
		t.Fatalf("Parse error: %v", err)
	}
	cfg := &config.Config{
		VRAMGB:      floatPtr(24),
		GPUCount:    1,
		ParamsB:     floatPtr(1.0),
		WeightDtype: "fp16",
		KVDtype:     "fp16",
		MaxModelLen: 4096,
		BlockSize:   16,
		Concurrency: 1,
		OverheadGB:  floatPtr(1.0),
		OverheadPct: floatPtr(0),
	}
	res, err := Evaluate(cfg, spec, tokens.Estimate{})
	if err != nil {
		t.Fatalf("Evaluate error: %v", err)
	}
	// per layer per tok: 8 * (128+128) * 2 = 4096 bytes.
	// 2 full layers * 4096 + 8 sliding layers * 1024 = 16384 layer-tokens * 4096 bytes = 64 MiB.
	if math.Abs(res.KVPerSeqMiB-64.0) > 1e-6 {
		t.Errorf("KVPerSeqMiB = %.4f, want 64.0", res.KVPerSeqMiB)
	}
}

func TestEvaluateBudgetOverflowAndDiffRegression(t *testing.T) {
	llama3, err := model.LoadFile(filepath.Join("..", "..", "testdata", "llama3-8b.json"))
	if err != nil {
		t.Fatalf("load llama3-8b: %v", err)
	}
	baseCfg := &config.Config{
		GPU:         "l4-24gb",
		GPUCount:    1,
		ParamsB:     floatPtr(8.0),
		WeightDtype: "fp8",
		KVDtype:     "fp8",
		MaxModelLen: 4096,
		BlockSize:   16,
		Concurrency: 8,
		OverheadGB:  floatPtr(2.5),
		OverheadPct: floatPtr(0),
	}
	headCfg := &config.Config{
		GPU:             "l4-24gb",
		GPUCount:        1,
		ParamsB:         floatPtr(8.0),
		WeightDtype:     "bf16",
		KVDtype:         "bf16",
		MaxModelLen:     8192,
		BlockSize:       16,
		Concurrency:     16,
		OverheadGB:      floatPtr(2.5),
		OverheadPct:     floatPtr(0),
		MaxVRAMDeltaPct: floatPtr(5.0),
	}
	baseRes, err := Evaluate(baseCfg, llama3, tokens.Estimate{})
	if err != nil {
		t.Fatalf("base Evaluate: %v", err)
	}
	if !baseRes.Passed {
		t.Fatalf("expected base fp8 L4 config to pass, got %+v", baseRes.Findings)
	}
	headRes, err := Evaluate(headCfg, llama3, tokens.Estimate{})
	if err != nil {
		t.Fatalf("head Evaluate: %v", err)
	}
	if headRes.Passed {
		t.Fatalf("expected head bf16 L4 config to fail budget")
	}

	diffRes, err := Diff(baseRes, headRes, headCfg.MaxVRAMDeltaPct)
	if err != nil {
		t.Fatalf("Diff error: %v", err)
	}
	if diffRes.Passed {
		t.Fatalf("expected diff to fail")
	}
	if diffRes.DeltaPeakGiB <= 0 || diffRes.DeltaMaxConcurrency >= 0 {
		t.Errorf("unexpected diff deltas: peak=%+.2f conc=%+d", diffRes.DeltaPeakGiB, diffRes.DeltaMaxConcurrency)
	}
	var sawOverflow, sawDelta bool
	for _, f := range diffRes.Findings {
		if f.RuleID == "KVG001" {
			sawOverflow = true
		}
		if f.RuleID == "KVG006" {
			sawDelta = true
		}
	}
	if !sawOverflow || !sawDelta {
		t.Errorf("expected both KVG001 and KVG006, got %+v", diffRes.Findings)
	}
}
