// Package optimize performs a bounded, deterministic search over explicit
// alternatives. Every candidate goes through the same gates as check.
package optimize

import (
	"cmp"
	"fmt"
	"github.com/Yashraj-Jangra/kvgate/internal/budget"
	"github.com/Yashraj-Jangra/kvgate/internal/config"
	"github.com/Yashraj-Jangra/kvgate/internal/model"
	"github.com/Yashraj-Jangra/kvgate/internal/tokens"
	"math"
	"slices"
	"strings"
)

type Space struct {
	GPUs, Weights, KV, Layouts    []string
	Counts, Contexts, Concurrency []int
	MinWeight, MinKV, Rank        string
	MinContext, MinConcurrency    int
	Prices                        map[string]float64
}
type Candidate struct {
	GPU         string   `json:"gpu"`
	Count       int      `json:"gpu_count"`
	Context     int      `json:"context"`
	Concurrency int      `json:"concurrency"`
	Weight      string   `json:"weight_dtype"`
	KV          string   `json:"kv_dtype"`
	Layout      string   `json:"layout"`
	Cost        *float64 `json:"cost_per_hour,omitempty"`
	Peak        float64  `json:"peak_gib"`
	Headroom    float64  `json:"limiting_headroom_gib"`
	Capacity    int      `json:"physical_concurrency"`
	Support     string   `json:"runtime_support"`
	Reason      string   `json:"rejection,omitempty"`
}
type Search struct {
	Accepted []Candidate    `json:"accepted"`
	Rejected []Candidate    `json:"rejected"`
	Best     *budget.Result `json:"best,omitempty"`
	Config   *config.Config `json:"-"`
	Rank     string         `json:"rank"`
	Notes    string         `json:"notes"`
}

func bits(d string) int {
	switch budget.NormalizeDtype(d) {
	case "fp32":
		return 32
	case "bf16", "fp16":
		return 16
	case "int8", "fp8":
		return 8
	case "int4":
		return 4
	}
	return 0
}
func fallback[T any](v []T, x T) []T {
	if len(v) == 0 {
		return []T{x}
	}
	return v
}
func (s *Space) defaults(c config.Config, m *model.Spec) error {
	if s.Rank == "" {
		s.Rank = "headroom"
	}
	if !slices.Contains([]string{"headroom", "cost", "precision", "capacity"}, s.Rank) {
		return fmt.Errorf("unknown rank %q", s.Rank)
	}
	if len(s.GPUs) == 0 {
		if c.VRAMGB != nil {
			s.GPUs = []string{"custom"}
		} else {
			for _, p := range budget.ListPresets() {
				s.GPUs = append(s.GPUs, p.Name)
			}
		}
	}
	for _, id := range s.GPUs {
		if _, ok := budget.LookupPreset(id); !ok && !(id == "custom" && c.VRAMGB != nil) {
			return fmt.Errorf("unknown device %q or missing vram_gb", id)
		}
	}
	for id, v := range s.Prices {
		if _, ok := budget.LookupPreset(id); !ok && id != "custom" || !(v >= 0) || math.IsInf(v*4096, 0) {
			return fmt.Errorf("invalid hourly price for %q", id)
		}
	}
	if s.Rank == "cost" && len(s.Prices) == 0 {
		return fmt.Errorf("cost ranking needs per-device prices")
	}
	context := c.MaxModelLen
	if context == 0 {
		context = m.MaxPositionEmbeddings
	}
	s.Counts = fallback(s.Counts, c.GPUCount)
	s.Contexts = fallback(s.Contexts, context)
	s.Concurrency = fallback(s.Concurrency, c.Concurrency)
	s.Weights = fallback(s.Weights, c.WeightDtype)
	s.KV = fallback(s.KV, c.KVDtype)
	layout := "pooled"
	if c.TensorParallel {
		layout = "tp"
	}
	s.Layouts = fallback(s.Layouts, layout)
	if s.MinWeight == "" {
		s.MinWeight = c.WeightDtype
	}
	if s.MinKV == "" {
		s.MinKV = c.KVDtype
	}
	if s.MinContext == 0 {
		s.MinContext = context
	}
	if s.MinConcurrency == 0 {
		s.MinConcurrency = c.Concurrency
	}
	if s.MinContext < 1 || s.MinConcurrency < 1 {
		return fmt.Errorf("positive context and concurrency floors required")
	}
	product := 1
	for _, size := range []int{len(s.GPUs), len(s.Counts), len(s.Contexts), len(s.Concurrency), len(s.Weights), len(s.KV), len(s.Layouts)} {
		if size > 4096/product {
			return fmt.Errorf("search exceeds 4096 combinations")
		}
		product *= size
	}
	for _, v := range s.Layouts {
		if v != "pooled" && v != "tp" {
			return fmt.Errorf("expected pooled or tp layout")
		}
	}
	for _, v := range append([]string{s.MinWeight}, s.Weights...) {
		if bits(v) == 0 {
			return fmt.Errorf("invalid weight precision %q", v)
		}
	}
	for _, v := range append([]string{s.MinKV}, s.KV...) {
		if bits(v) != 8 && bits(v) != 16 {
			return fmt.Errorf("invalid KV precision %q", v)
		}
	}
	devices := 0
	for _, n := range s.Counts {
		if n < 1 || n > 4096 {
			return fmt.Errorf("device count must be 1..4096")
		}
		devices += n
	}
	if product/len(s.Counts)*devices > 65536 {
		return fmt.Errorf("search exceeds 65536 device evaluations")
	}
	if slices.Min(s.Contexts) < 1 || slices.Min(s.Concurrency) < 1 {
		return fmt.Errorf("contexts and concurrency must be positive")
	}
	return nil
}

func (x Candidate) apply(c config.Config) config.Config {
	if x.GPU != "custom" {
		if !strings.EqualFold(x.GPU, c.GPU) {
			c.VRAMGB = nil
		}
		c.GPU = x.GPU
	}
	c.GPUCount, c.MaxModelLen, c.Concurrency = x.Count, x.Context, x.Concurrency
	c.WeightDtype, c.KVDtype = x.Weight, x.KV
	c.TensorParallel = x.Layout == "tp"
	return c
}

func (x Candidate) reject(s Space, m *model.Spec) string {
	switch {
	case x.Context < s.MinContext:
		return "below context floor"
	case x.Concurrency < s.MinConcurrency:
		return "below request floor"
	case bits(x.Weight) < bits(s.MinWeight):
		return "below weight precision floor"
	case bits(x.KV) < bits(s.MinKV):
		return "below KV precision floor"
	case m.MaxPositionEmbeddings > 0 && x.Context > m.MaxPositionEmbeddings:
		return "above declared model context"
	case s.Rank == "cost" && x.Cost == nil:
		return "unknown price"
	case strings.HasPrefix(x.GPU, "apple-") && x.Count > 1:
		return "unified memory cannot be pooled across hosts"
	}
	return ""
}
func Run(base config.Config, m *model.Spec, prompt tokens.Estimate, s Space) (Search, error) {
	out := Search{Accepted: []Candidate{}, Rejected: []Candidate{}, Notes: "1 GiB = 1024^3 bytes. Headroom is on the busiest device. Runtime support, quality and throughput are unknown. Prices are supplied per device-hour."}
	if m == nil || base.OverheadGB == nil || base.OverheadPct == nil {
		return out, fmt.Errorf("model and overhead settings required")
	}
	if err := base.Validate(); err != nil {
		return out, err
	}
	if _, ok := budget.LookupPreset(base.GPU); !ok && base.VRAMGB == nil {
		return out, fmt.Errorf("unknown input GPU %q", base.GPU)
	}
	if prompt.Tokens < 0 || prompt.Tokens > math.MaxInt-base.OutputTokens {
		return out, fmt.Errorf("invalid prompt plus output length")
	}
	if bits(base.WeightDtype) == 0 || bits(base.KVDtype) != 8 && bits(base.KVDtype) != 16 {
		return out, fmt.Errorf("unsupported input precision")
	}
	parameters := "declared params_b"
	if base.ParamsB == nil {
		if _, ok, note := m.EstimateParamsBillions(); !ok {
			return out, fmt.Errorf("cannot determine model parameters: %s", note)
		}
		parameters = "estimated from model dimensions"
	}
	if err := s.defaults(base, m); err != nil {
		return out, err
	}
	out.Rank = s.Rank
	out.Notes += fmt.Sprintf(" Floors: %d context tokens, %d requests, %d-bit weights and %d-bit KV. Parameters %s. Prompt %d tokens (%s). Overhead %g GiB + %g%% VRAM, additional device buffers %v GiB and engine reserves %g GiB.", s.MinContext, s.MinConcurrency, bits(s.MinWeight), bits(s.MinKV), parameters, prompt.Tokens, cmp.Or(prompt.Label, "no prompt"), *base.OverheadGB, *base.OverheadPct, base.DeviceOverheadGB, base.Engine.Extra())
	n := len(s.GPUs) * len(s.Counts) * len(s.Contexts) * len(s.Concurrency) * len(s.Weights) * len(s.KV) * len(s.Layouts)
	// Treat the Cartesian product as a mixed radix counter. Store only
	// summaries, never thousands of per-device reports.
	for i := 0; i < n; i++ {
		index := i
		next := func(size int) int { j := index % size; index /= size; return j }
		x := Candidate{GPU: s.GPUs[next(len(s.GPUs))], Count: s.Counts[next(len(s.Counts))], Context: s.Contexts[next(len(s.Contexts))], Concurrency: s.Concurrency[next(len(s.Concurrency))], Weight: budget.NormalizeDtype(s.Weights[next(len(s.Weights))]), KV: budget.NormalizeDtype(s.KV[next(len(s.KV))]), Layout: s.Layouts[next(len(s.Layouts))], Support: "unknown"}
		if price, ok := s.Prices[x.GPU]; ok {
			v := price * float64(x.Count)
			x.Cost = &v
		}
		x.Reason = x.reject(s, m)
		if x.Reason == "" {
			c := x.apply(base)
			r, err := budget.Evaluate(&c, m, prompt)
			if err != nil {
				x.Reason = err.Error()
			} else {
				x.Peak, x.Headroom, x.Capacity = r.PeakVRAMGiB, r.Hottest.CapacityGiB-r.Hottest.PeakGiB, r.MaxSafeConcurr
				for _, f := range r.Findings {
					x.Reason += f.RuleID + " " + f.Message + " "
				}
			}
		}
		if x.Reason != "" {
			out.Rejected = append(out.Rejected, x)
		} else {
			out.Accepted = append(out.Accepted, x)
		}
	}
	slices.SortFunc(out.Accepted, func(a, b Candidate) int {
		var primary int
		switch s.Rank {
		case "cost":
			primary = cmp.Compare(*a.Cost, *b.Cost)
		case "precision":
			primary = cmp.Or(cmp.Compare(bits(b.Weight), bits(a.Weight)), cmp.Compare(bits(b.KV), bits(a.KV)))
		case "capacity":
			primary = cmp.Compare(b.Capacity, a.Capacity)
		}
		return cmp.Or(primary, cmp.Compare(b.Headroom, a.Headroom), cmp.Compare(a.Count, b.Count), cmp.Compare(a.GPU, b.GPU), cmp.Compare(a.Weight, b.Weight), cmp.Compare(a.KV, b.KV), cmp.Compare(a.Layout, b.Layout), cmp.Compare(b.Context, a.Context), cmp.Compare(b.Concurrency, a.Concurrency))
	})
	if len(out.Accepted) > 0 {
		c := out.Accepted[0].apply(base)
		r, err := budget.Evaluate(&c, m, prompt)
		if err != nil {
			return out, err
		}
		out.Best, out.Config = r, &c
	}
	return out, nil
}
