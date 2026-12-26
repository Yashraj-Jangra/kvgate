package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"regexp"

	"github.com/Yashraj-Jangra/kvgate/internal/budget"
	"github.com/Yashraj-Jangra/kvgate/internal/config"
	"github.com/Yashraj-Jangra/kvgate/internal/report"
)

type gateTarget struct {
	Name   string `json:"name"`
	Config string `json:"config"`
}
type gatePolicy struct {
	Required []string `json:"required_targets"`
	VRAM     *float64 `json:"max_vram_pct"`
	Prompt   *int     `json:"max_prompt_tokens"`
	Minimum  *int     `json:"min_concurrency"`
	Growth   *float64 `json:"max_vram_delta_pct"`
}
type history struct {
	Schema int                `json:"schema"`
	Peaks  map[string]float64 `json:"peaks_gib"`
}
type gateRow struct {
	Name   string         `json:"name"`
	Config string         `json:"config"`
	Growth *float64       `json:"growth_pct,omitempty"`
	Report *budget.Result `json:"report"`
}
type gateReport struct {
	Version string    `json:"version"`
	Units   string    `json:"units"`
	Passed  bool      `json:"passed"`
	Targets []gateRow `json:"targets"`
}

func gateInput(path string, value any) error {
	f, e := os.Open(path)
	if e != nil {
		return e
	}
	defer f.Close()
	b, e := io.ReadAll(io.LimitReader(f, (1<<20)+1))
	if e != nil || len(b) > 1<<20 || bytes.Equal(bytes.TrimSpace(b), []byte("null")) {
		return fmt.Errorf("expected JSON up to 1 MiB in %s", path)
	}
	d := json.NewDecoder(bytes.NewReader(b))
	d.DisallowUnknownFields()
	if d.Decode(value) != nil || d.Decode(new(any)) != io.EOF {
		return fmt.Errorf("invalid JSON or unknown field in %s", path)
	}
	return nil
}

func tighter[T int | float64](local, org *T) *T {
	if org != nil && (local == nil || *org < *local) {
		return org
	}
	return local
}

func evaluateGate(manifest, policy, baseline string) (*gateReport, error) {
	var batch struct {
		Targets []gateTarget `json:"targets"`
	}
	if e := gateInput(manifest, &batch); e != nil {
		return nil, e
	}
	if len(batch.Targets) < 1 || len(batch.Targets) > 32 {
		return nil, fmt.Errorf("expected 1 to 32 targets")
	}
	var p gatePolicy
	if policy != "" {
		if e := gateInput(policy, &p); e != nil {
			return nil, e
		}
		if p.VRAM == nil && p.Prompt == nil && p.Minimum == nil && p.Growth == nil && len(p.Required) == 0 {
			return nil, fmt.Errorf("empty policy")
		}
		if p.Minimum != nil && *p.Minimum < 0 || p.VRAM != nil && (*p.VRAM <= 0 || *p.VRAM > 100) || p.Growth != nil && *p.Growth < 0 || p.Prompt != nil && *p.Prompt < 0 {
			return nil, fmt.Errorf("invalid policy limits")
		}
	}
	var prior history
	if baseline != "" {
		if e := gateInput(baseline, &prior); e != nil {
			return nil, e
		}
		if prior.Schema != 1 {
			return nil, fmt.Errorf("expected history schema 1")
		}
	} else if p.Growth != nil {
		return nil, fmt.Errorf("growth policy requires --baseline")
	}
	out := &gateReport{Version: cliVersion, Units: "1 GiB = 1024^3 bytes", Passed: true}
	names := map[string]bool{}
	valid := regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_.-]{0,63}$`)
	for _, target := range batch.Targets {
		if !valid.MatchString(target.Name) || names[target.Name] || target.Config == "" || !filepath.IsLocal(target.Config) {
			return nil, fmt.Errorf("expected unique target names and relative config paths")
		}
		names[target.Name] = true
		path := filepath.Join(filepath.Dir(manifest), target.Config)
		cfg, e := config.LoadFile(path)
		if e != nil {
			return nil, e
		}
		cfg.MaxVRAMPct = tighter(cfg.MaxVRAMPct, p.VRAM)
		cfg.MaxPromptTokens = tighter(cfg.MaxPromptTokens, p.Prompt)
		cfg.MaxVRAMDeltaPct = tighter(cfg.MaxVRAMDeltaPct, p.Growth)
		if p.Minimum != nil && (cfg.MinConcurrency == nil || *cfg.MinConcurrency < *p.Minimum) {
			cfg.MinConcurrency = p.Minimum
		}
		r, e := evaluateTarget(cfg, "", "")
		if e != nil {
			return nil, e
		}
		row := gateRow{Name: target.Name, Config: filepath.ToSlash(path), Report: r}
		if baseline != "" {
			old := prior.Peaks[target.Name]
			if old <= 0 {
				return nil, fmt.Errorf("missing positive historical peak for %s", target.Name)
			}
			delta := (r.PeakVRAMGiB - old) / old * 100
			if math.IsInf(delta, 0) || math.IsNaN(delta) {
				return nil, fmt.Errorf("invalid peak for %s", target.Name)
			}
			row.Growth = &delta
			if cap := cfg.MaxVRAMDeltaPct; cap != nil && delta > *cap {
				r.Passed = false
				r.Findings = append(r.Findings, budget.Finding{RuleID: "KVG006", Message: fmt.Sprintf("Peak grew by %.3f%% against %.4f GiB, limit %g%%", delta, old, *cap)})
			}
		}
		out.Passed = out.Passed && r.Passed
		out.Targets = append(out.Targets, row)
	}
	for _, name := range p.Required {
		if !names[name] {
			return nil, fmt.Errorf("required target %q is missing", name)
		}
	}
	return out, nil
}

func runGate(args []string, out, stderr io.Writer) int {
	fs := flag.NewFlagSet("gate", flag.ContinueOnError)
	fs.SetOutput(stderr)
	manifest := fs.String("targets", "", "JSON manifest of named YAML budgets")
	policy := fs.String("policy", "", "trusted organization limits in JSON")
	baseline := fs.String("baseline", "", "prior JSON snapshot for drift comparisons")
	save := fs.String("snapshot", "", "new path for a compact peak snapshot")
	format := fs.String("format", "table", "table, markdown, json or sarif")
	if e := fs.Parse(args); e != nil {
		if e == flag.ErrHelp {
			return exitPass
		}
		return exitError
	}
	fail := func(e error) int { fmt.Fprintln(stderr, "kvgate gate:", e); return exitError }
	if fs.NArg() != 0 || *manifest == "" {
		return fail(fmt.Errorf("expected --targets FILE"))
	}
	f, e := report.ValidateFormat(*format)
	if e != nil {
		return fail(e)
	}
	g, e := evaluateGate(*manifest, *policy, *baseline)
	if e != nil {
		return fail(e)
	}
	if *save != "" {
		h := history{1, map[string]float64{}}
		for _, row := range g.Targets {
			h.Peaks[row.Name] = row.Report.PeakVRAMGiB
		}
		if e = saveObservation(*save, h); e != nil {
			return fail(e)
		}
	}
	if f == report.FormatSARIF {
		targets := make([]report.GateTarget, 0, len(g.Targets))
		for _, row := range g.Targets {
			targets = append(targets, report.GateTarget{Name: row.Name, Path: row.Config, Result: row.Report, Growth: row.Growth})
		}
		if e = report.WriteGateSARIF(out, targets, g.Passed); e != nil {
			return fail(e)
		}
	} else if f == report.FormatJSON {
		if e = json.NewEncoder(out).Encode(g); e != nil {
			return fail(e)
		}
	} else {
		for _, row := range g.Targets {
			fmt.Fprintf(out, "\n## Target %s\n\n", row.Name)
			if row.Growth != nil {
				fmt.Fprintf(out, "Historical peak change %+.3f%%\n\n", *row.Growth)
			}
			if e = report.WriteCheck(out, row.Report, f); e != nil {
				return fail(e)
			}
		}
	}
	if !g.Passed {
		return exitFail
	}
	return exitPass
}
