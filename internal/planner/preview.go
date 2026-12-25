package planner

import (
	"fmt"
	"math"
	"strings"
)

// The static gate above this preview still controls the TUI exit code.
func (s *Session) preview(in Scenario, width int) []string {
	x := DefaultExperiment()
	a, err := s.Simulate(in, x)
	if err != nil {
		return []string{plain(err.Error())}
	}
	r := a.Replay
	series := func(metric func(int) float64, ceiling float64) string {
		const ramp = " .:-=+*#%@"
		var b strings.Builder
		n := len(r.Timeline)
		bins := min(n, min(64, max(1, width-12)))
		for i := 0; i < bins; i++ {
			v := 0.0
			for j := i * n / bins; j < (i+1)*n/bins; j++ {
				v = max(v, metric(j))
			}
			level := int(math.Ceil(v / max(ceiling, 1e-12) * float64(len(ramp)-1)))
			b.WriteByte(ramp[min(len(ramp)-1, max(0, level))])
		}
		return b.String()
	}
	gate := "PASS"
	if !r.Passed {
		gate = "FAIL"
	}
	return []string{
		fmt.Sprintf("SIMULATED %s  %.3f GiB peak", gate, r.Peak),
		fmt.Sprintf("%d/%d done, %d rejected, %d pending", r.Finished, a.Requests, r.Rejected, r.Unfinished),
		fmt.Sprintf("Seed %d, batch %d, %d steps (no wall time)", x.Generator.Seed, x.Profile.Batch, x.Profile.Steps),
		"Cache %  |" + series(func(i int) float64 { return r.Timeline[i].Pressure }, 100) + "|",
		"Blocked  |" + series(func(i int) float64 { return float64(r.Timeline[i].Blocked) }, float64(r.MaxBlocked)) + "|",
		fmt.Sprintf("Max blocked %d, hits %d, preemptions %d", r.MaxBlocked, r.Hits, r.Preempted),
		fmt.Sprintf("Buffer %.2f GiB, 1 GiB = 1024^3 bytes", a.Buffer),
		"Use kvgate simulate for traces and prices.",
	}
}
