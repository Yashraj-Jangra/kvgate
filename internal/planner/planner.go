// Package planner shares a read-only set of local inputs between interactive views.
package planner

import (
	"fmt"
	"path/filepath"
	"sort"
	"strings"

	"github.com/Yashraj-Jangra/kvgate/internal/budget"
	"github.com/Yashraj-Jangra/kvgate/internal/config"
	"github.com/Yashraj-Jangra/kvgate/internal/model"
	"github.com/Yashraj-Jangra/kvgate/internal/tokens"
	"github.com/Yashraj-Jangra/kvgate/internal/version"
	"github.com/Yashraj-Jangra/kvgate/testdata"
	"gopkg.in/yaml.v3"
)

type Model struct {
	Name    string
	File    string
	ParamsB *float64
	Context int
	spec    *model.Spec
}

type Scenario struct {
	Upload string `json:",omitempty"`
	Model  int
	Config config.Config
}

type Session struct {
	Version string
	Initial Scenario
	Models  []Model
	prompt  tokens.Estimate
	local   bool
}

func New(path string) (*Session, error) {
	if path == "" {
		return newSession(nil)
	}
	c, err := config.LoadFile(path)
	if err != nil {
		return nil, err
	}
	return newSession(c)
}

// FromModel starts a planner from a local decoder without requiring YAML.
// The export points back to the supplied file, wherever it is unpacked.
func FromModel(path string, params *float64) (*Session, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	c := &config.Config{ModelConfig: abs, ParamsB: params}
	c.ApplyDefaults()
	return newSession(c)
}

func newSession(loaded *config.Config) (*Session, error) {
	s := &Session{local: loaded != nil, Version: version.Current}
	var c config.Config
	if loaded != nil {
		c = *loaded
		if c.ModelConfig == "" {
			return nil, fmt.Errorf("model_config is required")
		}
		spec, err := model.LoadInputs(c.ResolvedModelPath(), c.ResolvedCheckpoint(), c.ModelRevision)
		if err != nil {
			return nil, err
		}
		if c.PromptTokens != nil {
			clearInputs(&c)
		} else {
			s.prompt, err = tokens.FromConfig(&c, "")
			if err != nil {
				return nil, err
			}
		}
		c.BaseDir = ""
		s.Models = append(s.Models, Model{spec.Name + " (local)", c.ModelConfig, c.ParamsB, c.MaxModelLen, spec})
	} else {
		c.ApplyDefaults()
		c.Concurrency = 16
		c.OutputTokens = 1024
		c.MaxModelLen = 8192
		c.ModelConfig = "llama3-8b.json"
		c.PromptFile = "system-prompt-base.txt"
		prompt, err := fixtures.Files.ReadFile(c.PromptFile)
		if err != nil {
			return nil, err
		}
		s.prompt = tokens.EstimateString(string(prompt))
		s.prompt.Source = c.PromptFile
	}
	moe := 671.0
	minimax, kimi := 230.0, 1000.0
	gptOSS, gemma := 20.91, 4.3
	for _, entry := range []Model{
		{Name: "Llama 3 8B", File: "llama3-8b.json"},
		{Name: "Qwen 2.5 7B Instruct", File: "qwen2.5-7b.json"},
		{Name: "Llama 2 7B", File: "llama2-7b-mha.json"},
		{Name: "Falcon 7B", File: "falcon-7b-mqa.json"},
		{Name: "DeepSeek V3 (main)", File: "deepseek-v3-mla.json", ParamsB: &moe},
		{Name: "Qwen3 8B", File: "qwen3-8b.json"},
		{Name: "Qwen3 30B A3B", File: "qwen3-30b-a3b.json"},
		{Name: "Mixtral 8x7B", File: "mixtral-8x7b.json"},
		{Name: "Mistral 7B v0.1", File: "mistral-7b-v0.1.json"},
		{Name: "Phi-3 Mini 4K", File: "phi3-mini-4k.json"},
		{Name: "GPT-2", File: "gpt2.json"},
		{Name: "Gemma 3 4B", File: "gemma3-4b.json", ParamsB: &gemma},
		{Name: "GPT-OSS 20B", File: "gpt-oss-20b.json", ParamsB: &gptOSS},
		{Name: "GLM-4 9B", File: "glm4-9b.json"},
		{Name: "MiniMax M2", File: "minimax-m2.json", ParamsB: &minimax},
		{Name: "Kimi K2 Instruct", File: "kimi-k2.json", ParamsB: &kimi},
		{Name: "Qwen3 Embedding 0.6B", File: "qwen3-embedding-0.6b.json"},
		{Name: "Qwen3 Reranker 0.6B", File: "qwen3-reranker-0.6b.json"},
	} {
		data, err := fixtures.Files.ReadFile(entry.File)
		if err != nil {
			return nil, err
		}
		entry.spec, err = model.Parse(data)
		if err != nil {
			return nil, err
		}
		entry.Context = min(entry.spec.MaxPositionEmbeddings, 8192)
		s.Models = append(s.Models, entry)
	}
	c.WeightDtype = budget.NormalizeDtype(c.WeightDtype)
	c.KVDtype = budget.NormalizeDtype(c.KVDtype)
	if c.VRAMGB == nil {
		c.GPU = strings.ToLower(c.GPU)
	}
	s.Initial = Scenario{Model: 0, Config: c}
	result, err := s.Evaluate(s.Initial)
	if err != nil {
		return nil, err
	}
	s.Initial.Config.MaxModelLen = result.MaxModelLen
	s.Models[0].Context = result.MaxModelLen
	return s, nil
}

// Evaluate only uses files loaded at startup. An interactive request cannot
// choose an arbitrary server-side file, even via a modified Config.
func (s *Session) Evaluate(in Scenario) (*budget.Result, error) {
	if in.Model < 0 || in.Model >= len(s.Models) {
		return nil, fmt.Errorf("invalid model")
	}
	c := in.Config
	prompt := s.prompt
	if c.PromptTokens != nil {
		var err error
		prompt, err = tokens.FromExact(*c.PromptTokens)
		if err != nil {
			return nil, err
		}
	}
	return budget.Evaluate(&c, s.Models[in.Model].spec, prompt)
}

type Option struct {
	Name           string
	Label          string
	Peak, Capacity float64
	Max            int
	Passed         bool
	Reason         string `json:",omitempty"`
}

type Analysis struct {
	Result           *budget.Result
	GPUs, Precisions []Option
	Diff             *budget.DiffResult `json:",omitempty"`
	Fit              int
	QueryHeads       int
}

func (s *Session) Analyze(in Scenario, base *Scenario) (*Analysis, error) {
	r, err := s.Evaluate(in)
	if err != nil {
		return nil, err
	}
	a := &Analysis{Result: r, QueryHeads: s.Models[in.Model].spec.NumAttentionHeads}
	var b *budget.Result
	delta := in.Config.MaxVRAMDeltaPct
	if base != nil {
		if delta == nil {
			delta = base.Config.MaxVRAMDeltaPct
		}
		b, err = s.Evaluate(*base)
		if err != nil {
			return nil, err
		}
		a.Diff, err = budget.Diff(b, r, delta)
		if err != nil {
			return nil, err
		}
	}
	// For a fixed workload, every gate either stays constant or becomes
	// stricter as concurrency rises. Search only for reductions that pass.
	passes := func(v *budget.Result) (bool, error) {
		if b == nil {
			return v.Passed, nil
		}
		diff, err := budget.Diff(b, v, delta)
		return err == nil && diff.Passed, err
	}
	if !r.Passed || (a.Diff != nil && !a.Diff.Passed) {
		candidate := in
		low, high := 0, in.Config.Concurrency
		for high-low > 1 {
			mid := low + (high-low)/2
			candidate.Config.Concurrency = mid
			v, err := s.Evaluate(candidate)
			if err != nil {
				return nil, err
			}
			ok, err := passes(v)
			if err != nil {
				return nil, err
			}
			if ok {
				low = mid
			} else {
				high = mid
			}
		}
		a.Fit = low
	}
	option := func(name string, candidate Scenario) (Option, error) {
		v, err := s.Evaluate(candidate)
		if err != nil {
			return Option{}, err
		}
		ok, err := passes(v)
		row := Option{Name: name, Peak: v.PeakVRAMGiB, Capacity: v.TotalVRAMGiB, Max: v.MaxSafeConcurr, Passed: ok}
		if err == nil && !ok {
			findings := v.Findings
			if b != nil {
				d, e := budget.Diff(b, v, delta)
				if e != nil {
					return Option{}, e
				}
				findings = d.Findings
			}
			for _, f := range findings {
				row.Reason += f.Message + " "
			}
			row.Reason = strings.TrimSpace(row.Reason)
		}
		return row, err
	}
	for _, p := range budget.ListPresets() {
		next := in
		next.Config.GPU = p.Name
		next.Config.VRAMGB = nil
		row, err := option(p.Name, next)
		if err != nil {
			return nil, err
		}
		row.Label = p.Label
		a.GPUs = append(a.GPUs, row)
	}
	sort.SliceStable(a.GPUs, func(i, j int) bool { return a.GPUs[i].Capacity < a.GPUs[j].Capacity })
	for _, w := range []string{"fp32", "bf16", "fp16", "fp8", "int8", "int4"} {
		next := in
		next.Config.WeightDtype = w
		if next.Config.QuantGroupSize > 0 && w != "int4" && w != "int8" {
			continue
		}
		row, err := option(w, next)
		if err == budget.ErrOffload {
			continue
		}
		if err != nil {
			return nil, err
		}
		a.Precisions = append(a.Precisions, row)
	}
	return a, nil
}

// YAML preserves paths relative to the original config. Bundled files are
// exported as siblings of the YAML by the web download.
func (s *Session) YAML(in Scenario) ([]byte, error) {
	if _, err := s.Evaluate(in); err != nil {
		return nil, err
	}
	c := in.Config
	c.ModelConfig = s.Models[in.Model].File
	c.Checkpoint, c.ModelRevision = "", ""
	if in.Model == 0 {
		c.Checkpoint, c.ModelRevision = s.Initial.Config.Checkpoint, s.Initial.Config.ModelRevision
	}
	initial := s.Initial.Config
	c.PromptFile, c.PromptFiles, c.ToolSchemas = initial.PromptFile, initial.PromptFiles, initial.ToolSchemas
	c.ChatTemplate, c.TokenizerFile = initial.ChatTemplate, initial.TokenizerFile
	if c.PromptTokens != nil {
		clearInputs(&c)
	}
	return yaml.Marshal(c)
}

func clearInputs(c *config.Config) {
	c.PromptFile, c.PromptFiles, c.ToolSchemas = "", nil, nil
	c.ChatTemplate, c.TokenizerFile = "", ""
}
