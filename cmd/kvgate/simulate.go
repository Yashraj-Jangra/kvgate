package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
	"unicode"

	"github.com/Yashraj-Jangra/kvgate/internal/planner"
	"github.com/Yashraj-Jangra/kvgate/internal/sim"
)

func readScenario(path string, dst any) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	return sim.StrictJSON(f, dst)
}

func runSimulate(args []string, out, stderr io.Writer) int {
	f := flag.NewFlagSet("simulate", flag.ContinueOnError)
	f.SetOutput(stderr)
	path := f.String("config", "", "local YAML plan (defaults to the bundled example)")
	input := f.String("scenario", "", "JSON experiment with profile, generator, prices and optional trace")
	trace := f.String("trace", "", "ordered JSON array of anonymized token counts")
	seed := f.Uint("seed", 42, "synthetic seed (uint32)")
	count := f.Int("requests", 60, "synthetic request count")
	format := f.String("format", "table", "table or json (includes every step)")
	fail := func(err error) int { fmt.Fprintln(stderr, "simulate:", err); return exitError }
	if err := f.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return exitPass
		}
		return exitError
	}
	if f.NArg() != 0 || (*format != "table" && *format != "json") || uint64(*seed) > 4294967295 {
		return fail(fmt.Errorf("use simulate --help for valid options"))
	}
	x := planner.DefaultExperiment()
	if *input != "" {
		if err := readScenario(*input, &x); err != nil {
			return fail(err)
		}
	}
	if *trace != "" {
		if x.Trace != nil {
			return fail(fmt.Errorf("supply only one trace"))
		}
		if err := readScenario(*trace, &x.Trace); err != nil {
			return fail(err)
		}
	}
	overrides := false
	f.Visit(func(option *flag.Flag) {
		switch option.Name {
		case "seed":
			x.Generator.Seed = uint32(*seed)
			overrides = true
		case "requests":
			x.Generator.Count = *count
			overrides = true
		}
	})
	if overrides && x.Trace != nil {
		return fail(fmt.Errorf("seed and requests only apply to synthetic workloads"))
	}
	s, err := planner.New(*path)
	if err != nil {
		return fail(err)
	}
	report, err := s.Simulate(s.Initial, x)
	if err != nil {
		return fail(err)
	}
	if *format == "json" {
		err = json.NewEncoder(out).Encode(report)
	} else {
		err = simulationTable(out, report)
	}
	if err != nil {
		return fail(err)
	}
	if !report.Passed {
		return exitFail
	}
	return exitPass
}

func simulationTable(out io.Writer, r *planner.Simulation) error {
	var b bytes.Buffer
	line := func(format string, args ...any) { fmt.Fprintf(&b, format+"\n", args...) }
	clean := func(s string) string {
		return strings.Map(func(c rune) rune {
			if unicode.IsControl(c) {
				return ' '
			}
			return c
		}, s)
	}
	a, p := r.Replay, r.Input.Profile
	status := "FAIL"
	if r.Passed {
		status = "PASS"
	}
	source := "provided"
	if r.Estimated {
		source = "estimated"
	}
	line("kvgate %s  /  SIMULATED  /  %s  /  %s", r.Version, r.Source, status)
	line("%s  %.3fB %s  /  %s  /  %s", clean(r.Model), r.ParamsB, source, clean(r.Hardware), r.Engine)
	line("%s weights, %s KV, %d context tokens, %d tokens/block", r.Weights, r.KV, r.Context, r.Block)
	if r.Source == "seeded" {
		line("Seed %d, %d turns, burst %d", r.Input.Generator.Seed, r.Input.Generator.Turns, r.Input.Generator.Spike)
	}
	line("Batch %d, queue %d, %d output tokens/step, sharing %t, retention %d, preempt %t", p.Batch, p.Queue, p.Decode, p.Share, p.Retain, p.Preempt)
	line("Buffer %.3f GiB (%.3f GiB + %g%% and extras), fragmentation %g%%", r.Buffer, r.Fixed, r.Percent, p.FragmentPct)
	line("Peak %.4f GiB, usable KV %.4f GiB, limiting GPU #%d at %g%% cap", a.Peak, a.Memory.Available, a.Memory.Device, a.Memory.LimitPct)
	line("%d/%d completed, %d unfinished, %d rejected (%d queue, %d size)", a.Finished, r.Requests, a.Unfinished, a.Rejected, a.QueueFull, a.TooLarge)
	line("Max blocked %d, prefix hits %d, evictions %d, preemptions %d", a.MaxBlocked, a.Hits, a.Evicted, a.Preempted)
	line("\nTimeline / maxima within each step interval")
	line("Steps        Peak GiB   Blocked   Cache pressure")
	stride := (len(a.Timeline) + 11) / 12
	for i := 0; i < len(a.Timeline); i += stride {
		end := min(i+stride, len(a.Timeline))
		peak, blocked, pressure := 0.0, 0, 0.0
		for _, v := range a.Timeline[i:end] {
			peak = max(peak, v.Peak)
			blocked = max(blocked, v.Blocked)
			pressure = max(pressure, v.Pressure)
		}
		line("%4d-%-4d   %8.3f   %7d   %7.2f%%", i, end-1, peak, blocked, pressure)
	}
	line("\nSame workload / memory sensitivity")
	for _, alt := range r.Alternatives {
		line("%-15s  %.4f GiB peak  %d completed  %d max blocked  %d rejected", alt.Name, alt.Peak, alt.Finished, alt.Blocked, alt.Rejected)
	}
	if r.Saved != nil {
		line("GPU weight savings (%s) %+.4f GiB", r.Input.Quantize, *r.Saved)
	}
	prices := r.Input.Prices
	line("\nCosts in %s, %g hours, uncertainty +/- %g%%", r.Currency, prices.Hours, prices.Spread)
	if prices.Provider != "" {
		line("Rate source %s (%s)", prices.Provider, prices.RateDate)
	}
	if prices.FX != nil {
		line("FX 1 %s = %g %s, %s (%s)", prices.Currency, *prices.FX, r.Currency, prices.FXSource, prices.FXDate)
	}
	if prices.Measured != nil {
		line("User-measured output %g tokens/s while active", *prices.Measured)
	}
	band := func(name string, v *sim.Range) {
		if v != nil {
			line("  %-29s %.6g  [%.6g, %.6g]", name, v.Value, v.Low, v.High)
		}
	}
	for _, c := range r.Costs {
		line("%g%% utilization / %.2f idle hours", c.Busy, c.Idle)
		band("Rental per hour", c.Hourly)
		band("Monthly rental", c.Monthly)
		if c.IdleCost != nil {
			line("  Idle rental included          %.6g", *c.IdleCost)
		}
		band("Monthly electricity", c.Power)
		band("Purchase", c.Purchase)
		band("Break-even (months)", c.Payback)
		band("Rental per 1M output tokens", c.Million)
		band("Monthly quantized savings", c.Savings)
		for _, note := range c.Notes {
			line("  - %s", note)
		}
	}
	for _, note := range r.Notes {
		line("* %s", note)
	}
	_, err := out.Write(b.Bytes())
	return err
}
