package budget

import (
	"errors"
	"fmt"
	"github.com/Yashraj-Jangra/kvgate/internal/config"
	"math"
)

var ErrOffload = errors.New("cpu_offload_gb exceeds the runtime weight estimate")

type Device struct {
	Index       int     `json:"index"`
	WeightGiB   float64 `json:"weight_gib"`
	KVGiB       float64 `json:"kv_gib"`
	OverheadGiB float64 `json:"overhead_gib"`
	PeakGiB     float64 `json:"peak_gib"`
	CapacityGiB float64 `json:"capacity_gib"`
	UsedPct     float64 `json:"used_pct"`
}

func (r *Result) allocate(c *config.Config, global float64) error {
	n := float64(r.GPUCount)
	uniform := len(c.DeviceWeightFractions) == 0
	capacity := r.TotalVRAMGiB / n
	for i := 0; i < c.GPUCount; i++ {
		share := 1 / n
		if !uniform {
			share = c.DeviceWeightFractions[i]
		}
		buffer := global / n
		if len(c.DeviceOverheadGB) > 0 {
			buffer += c.DeviceOverheadGB[i]
		}
		d := Device{Index: i, CapacityGiB: capacity, WeightGiB: r.WeightGiB * share, KVGiB: r.KVTotalGiB / n, OverheadGiB: buffer}
		d.PeakGiB = d.WeightGiB + d.KVGiB + buffer
		d.UsedPct = 100 * (d.PeakGiB / capacity)
		if math.IsInf(d.UsedPct, 0) || math.IsNaN(d.UsedPct) {
			return fmt.Errorf("device calculation outside supported range")
		}
		if i == 0 || d.PeakGiB > r.Hottest.PeakGiB {
			r.Hottest = d
		}
		r.Devices = append(r.Devices, d)
		possible := max(0, (capacity-d.WeightGiB-buffer)/(r.KVPerSeqGiB/n))
		if possible < float64(r.MaxSafeConcurr) {
			r.MaxSafeConcurr = int(math.Floor(possible))
		}
	}
	if !uniform || len(c.DeviceOverheadGB) > 0 {
		r.Assumptions = append(r.Assumptions, fmt.Sprintf("Assumed GPU weight fractions %v (empty means equal) and additional device buffers %v GiB. KV and global overhead divide evenly. GPU %d peaks at %.4f of %.4f GiB. Gates use the busiest device.", c.DeviceWeightFractions, c.DeviceOverheadGB, r.Hottest.Index, r.Hottest.PeakGiB, capacity))
	}
	r.PeakLowGiB = r.PeakVRAMGiB - min(global, c.OverheadUncertaintyGB)
	r.PeakHighGiB = r.PeakVRAMGiB + c.OverheadUncertaintyGB
	if math.IsInf(r.PeakHighGiB, 0) {
		return fmt.Errorf("overhead range outside supported range")
	}
	if c.OverheadUncertaintyGB > 0 {
		r.Assumptions = append(r.Assumptions, fmt.Sprintf("Assumed global overhead uncertainty ±%g GiB, floored at zero. Total peak range %.3f to %.3f GiB, busiest GPU upper peak %.3f of %.3f GiB. Gates use the central estimate.", c.OverheadUncertaintyGB, r.PeakLowGiB, r.PeakHighGiB, r.Hottest.PeakGiB+c.OverheadUncertaintyGB/n, capacity))
	}
	if c.CPUBudgetGB != nil {
		r.Assumptions = append(r.Assumptions, fmt.Sprintf("Assumed CPU weight offload %.4f GiB of %.4f GiB host budget. No KV offload, transfer staging or host runtime overhead included.", r.CPUWeightGiB, *c.CPUBudgetGB))
		if r.CPUWeightGiB > *c.CPUBudgetGB {
			r.Findings = append(r.Findings, Finding{RuleID: "KVG007", Message: fmt.Sprintf("CPU offload %.4f GiB exceeds cpu_budget_gb %.4f GiB. Reduce offload or reserve more host memory.", r.CPUWeightGiB, *c.CPUBudgetGB)})
		}
	}
	return nil
}
