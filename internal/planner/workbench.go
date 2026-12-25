package planner

import (
	"fmt"
	"github.com/Yashraj-Jangra/kvgate/internal/budget"
	"github.com/Yashraj-Jangra/kvgate/internal/model"
	"github.com/Yashraj-Jangra/kvgate/internal/optimize"
)

// Attach dropped model JSON to a private copy for this request only.
// Never interpret a submitted path or mutate the shared session.
func (s *Session) withModels(req *request) (*Session, error) {
	local := *s
	local.Models = append([]Model(nil), s.Models...)
	for _, in := range []*Scenario{&req.Scenario, req.Base} {
		if in == nil {
			continue
		}
		if in.Upload == "" {
			if in.Model < 0 || in.Model >= len(s.Models) {
				return nil, fmt.Errorf("invalid model")
			}
			continue
		}
		if len(in.Upload) > 48<<10 {
			return nil, fmt.Errorf("model config exceeds 48 KiB")
		}
		spec, err := model.Parse([]byte(in.Upload))
		if err != nil {
			return nil, err
		}
		spec.Source = "imported.json"
		in.Model = len(local.Models)
		local.Models = append(local.Models, Model{Name: spec.Name, File: spec.Source, spec: spec})
	}
	return &local, nil
}

type Point struct {
	Context, Requests int
	Peak              float64
	Passed            bool
	Reason            string
}

func (s *Session) Grid(in Scenario, base *Scenario) []Point {
	var points []Point
	var b *budget.Result
	delta := in.Config.MaxVRAMDeltaPct
	if base != nil {
		b, _ = s.Evaluate(*base)
		if delta == nil {
			delta = base.Config.MaxVRAMDeltaPct
		}
	}
	axis := func(v int) []int {
		v = min(100000000, v)
		start := max(1, v/4)
		return []int{start, max(start+1, v/2), max(start+2, v), max(start+3, v*2)}
	}
	for _, ctx := range axis(in.Config.MaxModelLen) {
		for _, n := range axis(in.Config.Concurrency) {
			pt := Point{Context: ctx, Requests: n}
			c := in
			c.Config.MaxModelLen = ctx
			c.Config.Concurrency = n
			r, err := s.Evaluate(c)
			if err != nil {
				pt.Reason = err.Error()
			} else {
				pt.Peak, pt.Passed = r.PeakVRAMGiB, r.Passed
				findings := r.Findings
				if b != nil {
					d, err := budget.Diff(b, r, delta)
					if err != nil {
						pt.Reason = err.Error()
						pt.Passed = false
					} else {
						pt.Passed, findings = d.Passed, d.Findings
					}
				}
				if len(findings) > 0 {
					pt.Reason = findings[0].Message
				}
			}
			points = append(points, pt)
		}
	}
	return points
}

func (s *Session) Choices(in Scenario, rank string, allowInt8 bool) (optimize.Search, error) {
	r, err := s.Evaluate(in)
	if err != nil {
		return optimize.Search{}, err
	}
	c := in.Config
	if c.GPUCount > 64 {
		return optimize.Search{}, fmt.Errorf("interactive search supports up to 64 devices")
	}
	space := optimize.Space{Rank: rank, Weights: []string{r.WeightDtype}}
	if allowInt8 && r.WeightDtype != "int4" && r.WeightDtype != "int8" {
		space.MinWeight = "int8"
		space.Weights = append(space.Weights, "int8")
	}
	if c.GPUCount < 8 && len(c.DeviceOverheadGB) == 0 && len(c.DeviceWeightFractions) == 0 {
		space.Counts = []int{c.GPUCount, c.GPUCount * 2}
	}
	return optimize.Run(c, s.Models[in.Model].spec, r.Prompt, space)
}
