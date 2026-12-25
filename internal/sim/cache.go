package sim

import (
	"fmt"
	"math"
	"slices"

	"github.com/Yashraj-Jangra/kvgate/internal/budget"
)

// Memory is derived from the shared evaluator, including replication, window
// policy, uneven device placement and engine caps. KV is evenly partitioned.
type Memory struct {
	Fixed     float64 `json:"fixed_gib"`
	Available float64 `json:"usable_cache_gib"`
	LimitPct  float64 `json:"device_limit_pct"`
	Device    int     `json:"limiting_device"`
	Over      bool    `json:"fixed_over_limit"`
	r         *budget.Result
	layer     float64
}

func memory(r *budget.Result, capPct *float64, p Profile) (Memory, error) {
	if r == nil || r.NumLayers < 1 || r.BlockSize < 1 || r.BlockSize > 100000000 || r.GPUCount < 1 || len(r.Devices) != r.GPUCount || r.KVPerTokenKiB <= 0 {
		return Memory{}, fmt.Errorf("invalid device or cache geometry")
	}
	limit := 100.0
	if r.Engine != nil {
		limit = min(limit, r.Engine.AllocationPct)
	}
	if capPct != nil {
		limit = min(limit, *capPct)
	}
	if !(limit > 0 && limit <= 100) {
		return Memory{}, fmt.Errorf("invalid utilization cap")
	}
	m := Memory{Fixed: r.WeightGiB + r.OverheadGiB, LimitPct: limit, Available: math.Inf(1), r: r, layer: r.KVPerTokenKiB / (1024 * 1024) / float64(r.NumLayers)}
	for _, d := range r.Devices {
		room := (d.CapacityGiB*(limit/100) - d.WeightGiB - d.OverheadGiB) * float64(r.GPUCount)
		if room < m.Available {
			m.Available, m.Device = room, d.Index
		}
	}
	m.Over = m.Available < 0
	m.Available = max(0, m.Available) * (1 - p.FragmentPct/100)
	return m, nil
}
func (m Memory) kv(n int) float64 {
	r := m.r
	all := float64(r.FullLayers) * float64(budget.BlockRound(n, r.BlockSize))
	window := float64(r.SlidingLayers) * float64(budget.BlockRound(min(n, r.SlidingWindow), r.BlockSize))
	return (all + window) * m.layer
}

// Only full, non-windowed blocks can be shared. A prefix is charged once
// while resident. Equal last-use ticks are ordered by prefix ID.
func (m Memory) shared(q Request) float64 {
	return float64(q.Prefix/m.r.BlockSize*m.r.BlockSize) * float64(m.r.FullLayers) * m.layer
}

type entry struct {
	size       float64
	last, refs int
}
type cache struct {
	entries map[int]*entry
	used    float64
	live    float64 // KV committed to requests already scheduled this step
	evicted int
}

func (c *cache) expire(t, retain int) {
	c.evicted = 0
	c.live = 0
	for id, e := range c.entries {
		if e.refs == 0 && t-e.last > retain {
			delete(c.entries, id)
			c.evicted++
		}
	}
	// The per-step total is rebuilt in a stable order even across platforms.
	ids := make([]int, 0, len(c.entries))
	for k := range c.entries {
		ids = append(ids, k)
	}
	slices.Sort(ids)
	c.used = 0
	for _, k := range ids {
		c.used += c.entries[k].size
	}
}

func (c *cache) take(q Request, t int, size, shared, limit float64) (ok, hit bool) {
	e := c.entries[q.PrefixID]
	// Never evict idle blocks for a turn that cannot fit. This also
	// bounds the cost of scanning a long queue against a full batch.
	live := size
	if e != nil && e.refs > 0 {
		live -= shared
	}
	if c.live+live > limit {
		return false, false
	}
	needed := size
	if e != nil {
		needed -= shared
	}
	for c.used+needed > limit {
		oldest, id := math.MaxInt, 0
		for k, v := range c.entries {
			if k != q.PrefixID && v.refs == 0 && (v.last < oldest || v.last == oldest && k < id) {
				oldest, id = v.last, k
			}
		}
		if id == 0 {
			return false, false
		}
		c.used -= c.entries[id].size
		delete(c.entries, id)
		c.evicted++
	}
	c.used += needed
	c.live += live
	hit = e != nil
	if shared > 0 {
		if e == nil {
			e = &entry{size: shared}
			c.entries[q.PrefixID] = e
		}
		e.last = t
		e.refs++
	}
	return true, hit
}
func (c *cache) drop(id, t int) {
	if e := c.entries[id]; e != nil {
		e.refs--
		if e.refs == 0 {
			c.live -= e.size
		}
		e.last = t
	}
}
