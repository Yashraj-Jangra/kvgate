package planner

import (
	"fmt"
	"github.com/Yashraj-Jangra/kvgate/internal/sim"
)

type Experiment struct {
	Profile   sim.Profile   `json:"profile"`
	Generator sim.Generator `json:"generator"`
	Trace     []sim.Request `json:"trace,omitempty"`
	Prices    sim.Prices    `json:"prices"`
	Quantize  string        `json:"quantize,omitempty"`
}

func DefaultExperiment() Experiment {
	p, g := sim.Defaults()
	return Experiment{Profile: p, Generator: g, Prices: sim.DefaultPrices(), Quantize: "int8"}
}

type Alternative struct {
	Name     string  `json:"name"`
	Peak     float64 `json:"peak_gib"`
	Finished int     `json:"finished"`
	Rejected int     `json:"rejected"`
	Blocked  int     `json:"max_blocked"`
	Passed   bool    `json:"passed"`
}
type Simulation struct {
	Version      string        `json:"version"`
	Source       string        `json:"source"`
	Input        Experiment    `json:"input"`
	Model        string        `json:"model"`
	Engine       string        `json:"engine"`
	Hardware     string        `json:"hardware"`
	Context      int           `json:"context"`
	Weights      string        `json:"weight_dtype"`
	KV           string        `json:"kv_dtype"`
	Block        int           `json:"block_size"`
	ParamsB      float64       `json:"params_b"`
	Estimated    bool          `json:"params_estimated"`
	Buffer       float64       `json:"buffer_gib"`
	Fixed        float64       `json:"fixed_buffer_gib"`
	Percent      float64       `json:"buffer_pct"`
	Requests     int           `json:"requests"`
	Replay       sim.Replay    `json:"replay"`
	Alternatives []Alternative `json:"sensitivity"`
	Currency     string        `json:"currency"`
	Costs        []sim.Cost    `json:"costs"`
	Saved        *float64      `json:"quantized_weight_savings_gib"`
	Notes        []string      `json:"assumptions"`
	Passed       bool          `json:"passed"`
}

func (s *Session) Simulate(in Scenario, x Experiment) (*Simulation, error) {
	r, err := s.Evaluate(in)
	if err != nil {
		return nil, err
	}
	prices := x.Prices
	if x.Quantize != "" && x.Quantize != "int4" && x.Quantize != "int8" {
		return nil, fmt.Errorf("choose int4, int8 or an empty quantize setting")
	}
	if prices.QuantRental != nil && x.Quantize == "" {
		return nil, fmt.Errorf("quantized rate requires a target precision")
	}
	costs, err := prices.Costs(r.GPUCount)
	if err != nil {
		return nil, err
	}
	trace := x.Trace
	source := "anonymous trace"
	if trace == nil {
		source = "seeded"
		trace, err = x.Generator.Generate()
		if err != nil {
			return nil, err
		}
	}
	capPct := in.Config.MaxVRAMPct
	a, err := sim.Run(r, capPct, x.Profile, trace)
	if err != nil {
		return nil, err
	}
	out := &Simulation{
		Version: s.Version, Source: source, Input: x, Model: r.ModelName, Engine: "generic", Hardware: fmt.Sprintf("%d x %s", r.GPUCount, r.GPULabel),
		Context: r.MaxModelLen, Weights: r.WeightDtype, KV: r.KVDtype, Block: r.BlockSize, ParamsB: r.ParamsB, Estimated: r.ParamsEstimated,
		Buffer: r.OverheadGiB, Fixed: r.OverheadFixedGiB, Percent: r.OverheadPct, Requests: len(trace), Replay: a, Currency: prices.Currency, Costs: costs, Passed: a.Passed,
		Notes: []string{
			"Simulated scheduling steps, not elapsed time or observed throughput. 1 GiB = 1024^3 bytes.",
			"Trace or generated token counts replace static prompt estimates, concurrency and output reserve. Run check separately for static gates.",
			"Memory includes weights, buffers and resident KV. Fragmentation reduces usable KV capacity after buffers.",
			"Price and measured throughput ranges vary independently by the selected percentage. No assumed performance or quality gain from quantization.",
		},
	}
	if r.Engine != nil {
		out.Engine = r.Engine.ID + " " + r.Engine.Version
	}
	if prices.Display != "" {
		out.Currency = prices.Display
	}
	for _, row := range costs {
		if row.Exceeded {
			out.Passed = false
		}
	}
	if a.Memory.Over {
		out.Notes = append(out.Notes, "Weights and overhead alone exceed the limiting device budget.")
	}
	if a.Unfinished > 0 {
		out.Notes = append(out.Notes, "Some requests remain at the horizon. Extend steps or compare batch limits.")
	}
	if a.QueueFull > 0 {
		out.Notes = append(out.Notes, "Queue overflow. Test a larger queue or reduce arrival bursts.")
	}
	if a.TooLarge > 0 {
		out.Notes = append(out.Notes, "Some turns exceed context or individual cache capacity. Check token counts, precision and memory.")
	}
	summary := func(name string, v sim.Replay) {
		out.Alternatives = append(out.Alternatives, Alternative{name, v.Peak, v.Finished, v.Rejected, v.MaxBlocked, v.Passed})
	}
	for _, batch := range []int{max(1, x.Profile.Batch/2), min(512, x.Profile.Batch*2)} {
		if batch == x.Profile.Batch {
			continue
		}
		p := x.Profile
		p.Batch = batch
		b, err := sim.Run(r, capPct, p, trace)
		if err != nil {
			return nil, err
		}
		summary(fmt.Sprintf("Batch %d", batch), b)
	}
	if x.Quantize != "" {
		candidate := in
		candidate.Config.WeightDtype = x.Quantize
		q, err := s.Evaluate(candidate)
		if err != nil {
			if prices.QuantRental != nil {
				return nil, fmt.Errorf("quantization comparison: %w", err)
			}
			out.Notes = append(out.Notes, "Quantization unavailable for these inputs.")
		} else {
			saved := r.WeightGiB - q.WeightGiB
			out.Saved = &saved
			alt, err := sim.Run(q, capPct, x.Profile, trace)
			if err != nil {
				return nil, err
			}
			summary(x.Quantize+" weights", alt)
			if !alt.Passed {
				out.Notes = append(out.Notes, "The quantized workload fails. Its quoted cost is hypothetical.")
			}
		}
	}
	return out, nil
}
