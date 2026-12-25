package sim

import (
	"fmt"
	"slices"

	"github.com/Yashraj-Jangra/kvgate/internal/budget"
)

type Step struct {
	Tick      int     `json:"step"`
	Peak      float64 `json:"peak_gib"`
	KV        float64 `json:"cache_gib"`
	Pressure  float64 `json:"cache_pct"`
	Active    int     `json:"active"`
	Blocked   int     `json:"blocked"`
	Rejected  int     `json:"rejected"`
	Preempted int     `json:"preempted"`
	Evicted   int     `json:"evicted"`
}
type Replay struct {
	Memory       Memory  `json:"memory"`
	Timeline     []Step  `json:"timeline"`
	Peak         float64 `json:"peak_gib"`
	MaxBlocked   int     `json:"max_blocked"`
	BlockedSteps int     `json:"request_steps_waiting"`
	Finished     int     `json:"finished"`
	Unfinished   int     `json:"unfinished"`
	Rejected     int     `json:"rejected"`
	QueueFull    int     `json:"queue_full"`
	TooLarge     int     `json:"too_large"`
	Preempted    int     `json:"preempted"`
	Evicted      int     `json:"evicted"`
	Hits         int     `json:"prefix_hits"`
	Passed       bool    `json:"passed"`
}

type job struct {
	Request
	index, done int
	shared      float64
}

// Run replays a fixed horizon. One step processes at most Decode tokens per
// active turn. In reservation mode every turn holds its final KV footprint.
// In preemptive mode lower-priority turns restart when a growing batch fills.
func Run(r *budget.Result, capPct *float64, p Profile, trace []Request) (Replay, error) {
	var out Replay
	if err := Validate(trace); err != nil {
		return out, err
	}
	if err := p.Validate(); err != nil {
		return out, err
	}
	if trace[len(trace)-1].Arrival >= p.Steps {
		return out, fmt.Errorf("last arrival must be before step %d", p.Steps)
	}
	m, err := memory(r, capPct, p)
	if err != nil {
		return out, err
	}
	out.Memory = m
	c := cache{entries: map[int]*entry{}}
	active, waiting := []*job{}, []*job{}
	next := 0
	for t := 0; t < p.Steps; t++ {
		point := Step{Tick: t}
		c.expire(t, p.Retain)
		// Give continuing turns priority. Rebuild references in dispatch order.
		for _, e := range c.entries {
			e.refs = 0
		}
		for next < len(trace) && trace[next].Arrival == t {
			q := trace[next]
			j := &job{Request: q, index: next}
			next++
			if q.Prompt+q.Output > r.MaxModelLen || m.kv(q.Prompt+q.Output) > m.Available {
				point.Rejected++
				out.TooLarge++
				continue
			}
			if p.Share {
				j.shared = m.shared(q)
			}
			waiting = append(waiting, j)
		}
		busy := map[int]bool{}
		running := make([]*job, 0, p.Batch)
		var pending []*job
		schedule := func(j *job, continuing bool) {
			blocked := j.Session != 0 && busy[j.Session]
			busy[j.Session] = true
			amount := min(j.Output, j.done+p.Decode)
			n := j.Prompt + j.Output
			if p.Preempt {
				n = j.Prompt + amount
			}
			if !blocked && len(running) < p.Batch {
				if ok, hit := c.take(j.Request, t, m.kv(n), j.shared, m.Available); ok {
					if !continuing && hit {
						out.Hits++
					}
					j.done = amount
					running = append(running, j)
					return
				}
			}
			if continuing {
				point.Preempted++
				j.done = 0
			}
			pending = append(pending, j)
		}
		for _, j := range active {
			schedule(j, true)
		}
		for _, j := range waiting {
			schedule(j, false)
		}
		slices.SortFunc(pending, func(a, b *job) int { return a.index - b.index })
		if n := len(pending) - p.Queue; n > 0 {
			point.Rejected += n
			out.QueueFull += n
			pending = pending[:p.Queue]
		}
		waiting = pending
		active = active[:0]
		for _, j := range running {
			if j.done == j.Output {
				out.Finished++
				c.drop(j.PrefixID, t)
			} else {
				active = append(active, j)
			}
		}
		point.Active = len(running)
		point.Blocked = len(waiting)
		point.Evicted = c.evicted
		point.KV = c.used
		point.Peak = m.Fixed + c.used
		if m.Available > 0 {
			point.Pressure = 100 * (c.used / m.Available)
		}
		out.Peak = max(out.Peak, point.Peak)
		out.MaxBlocked = max(out.MaxBlocked, point.Blocked)
		out.BlockedSteps += point.Blocked
		out.Rejected += point.Rejected
		out.Evicted += point.Evicted
		out.Preempted += point.Preempted
		out.Timeline = append(out.Timeline, point)
	}
	out.Unfinished = len(waiting) + len(active)
	out.Passed = !m.Over && out.Rejected == 0 && out.Unfinished == 0
	return out, nil
}
