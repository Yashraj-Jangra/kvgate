package report

import (
	"encoding/csv"
	"fmt"
	"io"
	"strings"

	"github.com/Yashraj-Jangra/kvgate/internal/budget"
	"github.com/Yashraj-Jangra/kvgate/internal/version"
)

// WriteCSV emits a rectangular table with explicit units. Never let an
// untrusted model label, file name or warning become a spreadsheet formula.
func WriteCSV(w io.Writer, r *budget.Result, d *budget.DiffResult) error {
	c := csv.NewWriter(w)
	row := func(kind, name string, value any, unit, source string) {
		fields := []string{kind, name, fmt.Sprint(value), unit, source}
		for i, v := range fields {
			trimmed := strings.TrimSpace(v)
			if trimmed != "" && strings.ContainsAny(trimmed[:1], "=+-@") {
				if _, numeric := value.(float64); i != 2 || !numeric {
					fields[i] = "'" + v
				}
			}
		}
		_ = c.Write(fields)
	}
	row("Section", "Metric", "Value", "Unit", "Source")
	row("Report", "Version", version.Current, "", "kvgate")
	row("Report", "Units", "1 GiB = 1024^3 bytes", "", "binary")
	row("Report", "Gate", r.Passed, "", "current plan")
	row("Estimate", "Peak", r.PeakVRAMGiB, "GiB", "weights + KV + buffers")
	row("Estimate", "Capacity", r.TotalVRAMGiB, "GiB", r.GPULabel)
	row("Estimate", "Weights", r.WeightGiB, "GiB", r.WeightDtype)
	row("Estimate", "KV cache", r.KVTotalGiB, "GiB", r.KVDtype)
	row("Estimate", "Overhead", r.OverheadGiB, "GiB", "all buffers")
	row("Estimate", "Max concurrency", r.MaxSafeConcurr, "requests", "physical capacity")
	for _, x := range r.Inputs {
		row(x.Kind, x.Name, x.Value, x.Unit, x.Source)
	}
	for _, x := range r.Devices {
		row("Device", fmt.Sprintf("GPU %d", x.Index), x.PeakGiB, "GiB", "per-device peak")
	}
	notes, findings := r.Assumptions, r.Findings
	if d != nil {
		row("Comparison", "Gate", d.Passed, "", "including regression policy")
		row("Comparison", "Baseline peak", d.Base.PeakVRAMGiB, "GiB", "pinned")
		row("Comparison", "Peak change", d.DeltaPeakGiB, "GiB", "current minus pinned")
		notes, findings = d.Assumptions, d.Findings
	}
	for _, note := range notes {
		row("Assumption", "Note", note, "", "estimate")
	}
	for _, f := range findings {
		row("Warning", f.RuleID, f.Message, "", "gate")
	}
	c.Flush()
	return c.Error()
}
