package planner

import (
	"errors"
	"github.com/Yashraj-Jangra/kvgate/internal/budget"
	"strings"
)

type apiPlan struct {
	Model, GPU     string
	GPUCount       int    `json:"gpu_count"`
	TensorParallel bool   `json:"tensor_parallel"`
	Weight         string `json:"weight_dtype"`
	KV             string `json:"kv_dtype"`
	Context        int    `json:"max_model_len"`
	Concurrency    int
	Output         *int     `json:"output_tokens"`
	Prompt         *int     `json:"prompt_tokens"`
	Block          int      `json:"block_size"`
	Buffer         *float64 `json:"overhead_gib"`
	Percent        *float64 `json:"overhead_pct"`
	Cap            *float64 `json:"max_vram_pct"`
	Min            *int     `json:"min_concurrency"`
	PromptCap      *int     `json:"max_prompt_tokens"`
	Delta          *float64 `json:"max_vram_delta_pct"`
}
type apiRequest struct {
	Plan, Base, Head apiPlan
	Rank             string
	Int8             bool `json:"allow_int8"`
	Seed             *uint32
	Requests, Steps  int
}

func (s *Session) scenario(p apiPlan) (Scenario, error) {
	for i, m := range s.Models {
		if strings.TrimSuffix(m.File, ".json") != p.Model {
			continue
		}
		c := s.Initial.Config
		c.ModelConfig = m.File
		c.ParamsB = m.ParamsB
		c.GPU = p.GPU
		c.GPUCount = p.GPUCount
		c.TensorParallel = p.TensorParallel
		c.WeightDtype = p.Weight
		c.KVDtype = p.KV
		c.MaxModelLen = m.Context
		if p.Context != 0 {
			c.MaxModelLen = p.Context
		}
		if p.Concurrency != 0 {
			c.Concurrency = p.Concurrency
		}
		if p.Output != nil {
			c.OutputTokens = *p.Output
		}
		if p.Prompt != nil {
			clearInputs(&c)
			c.PromptTokens = p.Prompt
		}
		c.BlockSize = p.Block
		c.OverheadGB = p.Buffer
		c.OverheadPct = p.Percent
		c.MaxVRAMPct = p.Cap
		c.MinConcurrency = p.Min
		c.MaxPromptTokens = p.PromptCap
		c.MaxVRAMDeltaPct = p.Delta
		c.ApplyDefaults()
		return Scenario{Config: c, Model: i}, nil
	}
	return Scenario{}, errors.New("unknown model")
}

func (s *Session) compute(op string, q apiRequest) (any, error) {
	if op == "diff" {
		b, e := s.scenario(q.Base)
		if e != nil {
			return nil, e
		}
		h, e := s.scenario(q.Head)
		if e != nil {
			return nil, e
		}
		base, e := s.Evaluate(b)
		if e != nil {
			return nil, e
		}
		head, e := s.Evaluate(h)
		if e != nil {
			return nil, e
		}
		limit := q.Head.Delta
		if limit == nil {
			limit = q.Base.Delta
		}
		return budget.Diff(base, head, limit)
	}
	in, e := s.scenario(q.Plan)
	if e != nil {
		return nil, e
	}
	switch op {
	case "check":
		return s.Evaluate(in)
	case "optimize":
		return s.Choices(in, q.Rank, q.Int8)
	case "simulate":
		x := DefaultExperiment()
		if q.Seed != nil {
			x.Generator.Seed = *q.Seed
		}
		if q.Requests != 0 {
			x.Generator.Count = q.Requests
		}
		if q.Steps != 0 {
			x.Profile.Steps = q.Steps
		}
		return s.Simulate(in, x)
	}
	return nil, errors.New("unknown operation")
}
