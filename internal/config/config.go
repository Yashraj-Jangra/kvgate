package config

import (
	"github.com/Yashraj-Jangra/kvgate/internal/localfile"

	"fmt"
	"io"
	"math"
	"path/filepath"
	"strings"

	"github.com/Yashraj-Jangra/kvgate/internal/engine"
	"gopkg.in/yaml.v3"
)

const (
	DefaultGPU         = "h100-80gb"
	DefaultGPUCount    = 1
	DefaultWeightDtype = "bf16"
	DefaultKVDtype     = "bf16"
	DefaultBlockSize   = 16
	DefaultConcurrency = 1
	DefaultOverheadGiB = 2.5
	DefaultOverheadPct = 0.0
	MaxOverheadPct     = 95.0
)

// Config represents a kvgate.yaml file.
type Config struct {
	Engine                engine.Options `yaml:"engine,omitempty"`
	DeviceWeightFractions []float64      `yaml:"device_weight_fractions,omitempty"`
	DeviceOverheadGB      []float64      `yaml:"device_overhead_gb,omitempty"`
	OverheadUncertaintyGB float64        `yaml:"overhead_uncertainty_gb,omitempty"`
	CPUOffloadGB          float64        `yaml:"cpu_offload_gb,omitempty"`
	CPUBudgetGB           *float64       `yaml:"cpu_budget_gb,omitempty"`
	QuantGroupSize        int            `yaml:"quant_group_size,omitempty"`
	QuantScaleBytes       int            `yaml:"quant_scale_bytes,omitempty"`
	QuantZeroBytes        int            `yaml:"quant_zero_bytes,omitempty"`
	Checkpoint            string         `yaml:"checkpoint,omitempty"`
	ModelRevision         string         `yaml:"model_revision,omitempty"`
	GPU                   string         `yaml:"gpu,omitempty"`
	VRAMGB                *float64       `yaml:"vram_gb,omitempty"`
	GPUCount              int            `yaml:"gpu_count"`
	TensorParallel        bool           `yaml:"tensor_parallel,omitempty"`
	FullKVCache           bool           `yaml:"full_kv_cache,omitempty"`
	ModelConfig           string         `yaml:"model_config"`
	ParamsB               *float64       `yaml:"params_b,omitempty"`
	WeightDtype           string         `yaml:"weight_dtype"`
	KVDtype               string         `yaml:"kv_dtype"`
	MaxModelLen           int            `yaml:"max_model_len"`
	OutputTokens          int            `yaml:"output_tokens"`
	BlockSize             int            `yaml:"block_size"`
	Concurrency           int            `yaml:"concurrency"`
	PromptFile            string         `yaml:"prompt_file,omitempty"`
	PromptFiles           []string       `yaml:"prompt_files,omitempty"`
	ToolSchemas           []string       `yaml:"tool_schemas,omitempty"`
	ChatTemplate          string         `yaml:"chat_template,omitempty"`
	TokenizerFile         string         `yaml:"tokenizer_file,omitempty"`
	PromptTokens          *int           `yaml:"prompt_tokens,omitempty"`
	OverheadGB            *float64       `yaml:"overhead_gb"`
	OverheadPct           *float64       `yaml:"overhead_pct"`
	MaxVRAMPct            *float64       `yaml:"max_vram_pct,omitempty"`
	MaxPromptTokens       *int           `yaml:"max_prompt_tokens,omitempty"`
	MinConcurrency        *int           `yaml:"min_concurrency,omitempty"`
	MaxVRAMDeltaPct       *float64       `yaml:"max_vram_delta_pct,omitempty"`

	// BaseDir is the directory containing the loaded YAML file, used to resolve
	// relative model_config and prompt_file paths.
	BaseDir string `yaml:"-" json:"-"`
}

// LoadFile reads, parses, applies defaults, resolves relative paths, and
// validates a kvgate YAML config file.
func LoadFile(path string) (*Config, error) {
	data, err := localfile.Read(path, localfile.YAML)
	if err != nil {
		return nil, fmt.Errorf("read config %q: %w", path, err)
	}
	absDir, err := filepath.Abs(filepath.Dir(path))
	if err != nil {
		return nil, fmt.Errorf("resolve config directory for %q: %w", path, err)
	}
	cfg, err := Parse(data, absDir)
	if err != nil {
		return nil, fmt.Errorf("parse config %q: %w", path, err)
	}
	return cfg, nil
}

// Parse parses YAML config bytes, sets defaults, resolves relative paths against
// baseDir, and validates all fields.
func Parse(data []byte, baseDir string) (*Config, error) {
	var doc yaml.Node
	if err := yaml.Unmarshal(data, &doc); err != nil {
		return nil, fmt.Errorf("invalid yaml: %w", err)
	}
	if len(doc.Content) != 1 || doc.Content[0].Kind != yaml.MappingNode {
		return nil, fmt.Errorf("expected a YAML mapping")
	}
	fields := doc.Content[0].Content
	for i := 0; i < len(fields); i += 2 {
		switch fields[i].Value {
		case "gpu_count", "concurrency", "block_size":
			if fields[i+1].ShortTag() == "!!null" {
				return nil, fmt.Errorf("%s cannot be null", fields[i].Value)
			}
		}
	}
	var cfg Config
	// Default omitted counts before decoding so explicit zero is validated.
	cfg.GPUCount, cfg.BlockSize, cfg.Concurrency = DefaultGPUCount, DefaultBlockSize, DefaultConcurrency
	dec := yaml.NewDecoder(strings.NewReader(string(data)))
	dec.KnownFields(true)
	if err := dec.Decode(&cfg); err != nil {
		return nil, fmt.Errorf("invalid yaml: %w", err)
	}
	if err := dec.Decode(new(any)); err != io.EOF {
		return nil, fmt.Errorf("expected a single YAML document")
	}
	if cfg.GPUCount == 0 || cfg.BlockSize == 0 || cfg.Concurrency == 0 {
		return nil, fmt.Errorf("gpu_count, block_size and concurrency must be positive")
	}
	cfg.BaseDir = baseDir
	cfg.ApplyDefaults()
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	return &cfg, nil
}

// ApplyDefaults populates zero-valued optional configuration fields.
func (c *Config) ApplyDefaults() {
	c.GPU = strings.TrimSpace(c.GPU)
	c.WeightDtype = strings.TrimSpace(c.WeightDtype)
	c.KVDtype = strings.TrimSpace(c.KVDtype)
	c.ModelConfig = strings.TrimSpace(c.ModelConfig)
	c.PromptFile = strings.TrimSpace(c.PromptFile)

	if c.GPU == "" && c.VRAMGB == nil {
		c.GPU = DefaultGPU
	}
	if c.GPUCount == 0 {
		c.GPUCount = DefaultGPUCount
	}
	if c.WeightDtype == "" {
		c.WeightDtype = DefaultWeightDtype
	}
	if c.KVDtype == "" {
		c.KVDtype = DefaultKVDtype
	}
	if c.BlockSize == 0 {
		c.BlockSize = DefaultBlockSize
	}
	if c.Concurrency == 0 {
		c.Concurrency = DefaultConcurrency
	}
	if c.OverheadGB == nil {
		v := DefaultOverheadGiB
		c.OverheadGB = &v
	}
	if c.OverheadPct == nil {
		v := DefaultOverheadPct
		c.OverheadPct = &v
	}
}

// Validate checks bounds and required combinations on a Config.
func (c *Config) Validate() error {
	if _, err := c.Engine.Resolve(); err != nil {
		return err
	}
	if c.GPUCount > 4096 {
		return fmt.Errorf("gpu_count exceeds 4096")
	}
	valid := func(f float64) bool { return f >= 0 && !math.IsInf(f, 0) }
	if !valid(c.CPUOffloadGB) || c.CPUBudgetGB != nil && !valid(*c.CPUBudgetGB) || c.CPUOffloadGB > 0 && c.CPUBudgetGB == nil {
		return fmt.Errorf("cpu_offload_gb needs a finite nonnegative cpu_budget_gb")
	}
	if !valid(c.OverheadUncertaintyGB) {
		return fmt.Errorf("overhead_uncertainty_gb must be finite and nonnegative")
	}
	for _, list := range [][]float64{c.DeviceOverheadGB, c.DeviceWeightFractions} {
		if len(list) > 0 && len(list) != c.GPUCount {
			return fmt.Errorf("device lists must match gpu_count")
		}
		for _, v := range list {
			if !valid(v) {
				return fmt.Errorf("device values must be finite and nonnegative")
			}
		}
	}
	if len(c.DeviceWeightFractions) > 0 {
		sum := 0.0
		for _, v := range c.DeviceWeightFractions {
			sum += v
		}
		if math.Abs(sum-1) > 1e-12 {
			return fmt.Errorf("device_weight_fractions must sum to one")
		}
	}
	if c.QuantGroupSize != 0 || c.QuantScaleBytes != 0 || c.QuantZeroBytes != 0 {
		if c.QuantGroupSize < 1 || c.QuantGroupSize > 1<<24 || c.QuantScaleBytes < 1 || c.QuantScaleBytes > 16 || c.QuantZeroBytes < 0 || c.QuantZeroBytes > 16 {
			return fmt.Errorf("quantization requires quant_group_size 1..16777216, quant_scale_bytes 1..16 and quant_zero_bytes 0..16")
		}
	}
	for _, field := range []struct {
		name  string
		value *float64
	}{
		{"vram_gb", c.VRAMGB}, {"params_b", c.ParamsB}, {"overhead_gb", c.OverheadGB},
		{"overhead_pct", c.OverheadPct}, {"max_vram_pct", c.MaxVRAMPct}, {"max_vram_delta_pct", c.MaxVRAMDeltaPct},
	} {
		if v := field.value; v != nil && (math.IsNaN(*v) || math.IsInf(*v, 0)) {
			return fmt.Errorf("%s must be finite", field.name)
		}
	}
	if c.VRAMGB != nil && *c.VRAMGB <= 0 {
		return fmt.Errorf("vram_gb must be > 0, got %g", *c.VRAMGB)
	}
	if c.GPUCount < 1 {
		return fmt.Errorf("gpu_count must be >= 1, got %d", c.GPUCount)
	}
	if c.ParamsB != nil && *c.ParamsB <= 0 {
		return fmt.Errorf("params_b must be > 0, got %g", *c.ParamsB)
	}
	if c.MaxModelLen < 0 {
		return fmt.Errorf("max_model_len must be >= 0, got %d", c.MaxModelLen)
	}
	if c.OutputTokens < 0 {
		return fmt.Errorf("output_tokens must be >= 0, got %d", c.OutputTokens)
	}
	if c.BlockSize < 1 {
		return fmt.Errorf("block_size must be >= 1, got %d", c.BlockSize)
	}
	if c.Concurrency < 1 {
		return fmt.Errorf("concurrency must be >= 1, got %d", c.Concurrency)
	}
	if c.PromptTokens != nil && *c.PromptTokens < 0 {
		return fmt.Errorf("prompt_tokens must be >= 0, got %d", *c.PromptTokens)
	}
	if c.OverheadGB != nil && *c.OverheadGB < 0 {
		return fmt.Errorf("overhead_gb must be >= 0, got %g", *c.OverheadGB)
	}
	if c.OverheadPct != nil && (*c.OverheadPct < 0 || *c.OverheadPct > MaxOverheadPct) {
		return fmt.Errorf("overhead_pct must be between 0 and %g, got %g", MaxOverheadPct, *c.OverheadPct)
	}
	if c.MaxVRAMPct != nil && (*c.MaxVRAMPct <= 0 || *c.MaxVRAMPct > 100) {
		return fmt.Errorf("max_vram_pct must be in (0, 100], got %g", *c.MaxVRAMPct)
	}
	if c.MaxPromptTokens != nil && *c.MaxPromptTokens < 0 {
		return fmt.Errorf("max_prompt_tokens must be >= 0, got %d", *c.MaxPromptTokens)
	}
	if c.MinConcurrency != nil && *c.MinConcurrency < 0 {
		return fmt.Errorf("min_concurrency must be >= 0, got %d", *c.MinConcurrency)
	}
	if c.MaxVRAMDeltaPct != nil && *c.MaxVRAMDeltaPct < 0 {
		return fmt.Errorf("max_vram_delta_pct must be >= 0, got %g", *c.MaxVRAMDeltaPct)
	}
	return nil
}

// ResolvedModelPath returns model_config resolved relative to BaseDir when relative.
func (c *Config) ResolvedModelPath() string {
	return resolvePath(c.BaseDir, c.ModelConfig)
}

// ResolvedPromptPath returns prompt_file resolved relative to BaseDir when relative.
func (c *Config) ResolvedPromptPath() string {
	return resolvePath(c.BaseDir, c.PromptFile)
}

func (c *Config) ResolvedCheckpoint() string { return resolvePath(c.BaseDir, c.Checkpoint) }

func resolvePath(baseDir, p string) string {
	if p == "" || filepath.IsAbs(p) || baseDir == "" {
		return p
	}
	return filepath.Join(baseDir, p)
}

// StarterYAML returns a commented starter kvgate.yaml template for `kvgate init`.
func StarterYAML() string {
	return `# kvgate budget config (values in GiB, 1 GiB = 1024^3 bytes)
gpu: h100-80gb            # run kvgate list to see all hardware presets
# vram_gb: 80             # optional custom per-GPU VRAM override (GiB)
gpu_count: 1              # pooled GPU count
# tensor_parallel: true   # one tensor-parallel group, including KV replication
# full_kv_cache: true     # reserve the full context even for windowed layers

model_config: ./config.json
# params_b: 8.03          # total resident parameters in billions, including inactive experts

weight_dtype: bf16        # fp32, fp16, bf16, fp8, int8, int4
kv_dtype: bf16            # fp16, bf16, fp8, int8

max_model_len: 8192       # serving engine max sequence length
output_tokens: 1024       # expected generation tokens per request
block_size: 16            # engine KV block size
concurrency: 16           # target concurrent sequences

# prompt_file: ./system_prompt.txt
# prompt_tokens: 512      # optional exact override (bypasses offline heuristic)

overhead_gb: 2.5          # explicit device/activation/fragmentation buffer (GiB)
overhead_pct: 0           # optional extra % of total VRAM reserved (0-95)

# Optional CI thresholds:
# max_vram_pct: 90
# max_prompt_tokens: 4096
# min_concurrency: 8
# max_vram_delta_pct: 5   # used by kvgate diff
`
}
