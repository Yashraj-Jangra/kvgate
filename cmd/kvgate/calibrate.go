package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"time"

	"github.com/Yashraj-Jangra/kvgate/internal/observe"
	"github.com/Yashraj-Jangra/kvgate/internal/planner"
)

type calibrationOutput struct {
	Version     string          `json:"version"`
	Comparison  observe.Report  `json:"comparison"`
	Validation  *observe.Report `json:"validation,omitempty"`
	Assumptions []string        `json:"assumptions"`
}

func runCalibrate(args []string, out, stderr io.Writer) int {
	fs := flag.NewFlagSet("calibrate", flag.ContinueOnError)
	fs.SetOutput(stderr)
	input := fs.String("input", "", "redacted JSON recording")
	config := fs.String("config", "", "optional YAML fallback for missing predicted_gib")
	holdout := fs.String("holdout", "", "second recording from a different workload")
	holdConfig := fs.String("holdout-config", "", "optional separate YAML baseline for the held-out recording")
	profile := fs.String("profile", "", "evaluate a previously frozen profile")
	save := fs.String("save", "", "write a new advisory profile without overwriting files")
	format := fs.String("format", "table", "table or json")
	asOf := fs.String("as-of", "", "report time in RFC3339 (default now)")
	fail := func(err error) int { fmt.Fprintln(stderr, "calibrate:", err); return exitError }
	if err := fs.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return exitPass
		}
		return exitError
	}
	if fs.NArg() != 0 || *input == "" || (*format != "table" && *format != "json") || *profile != "" && *save != "" || *holdConfig != "" && *holdout == "" {
		return fail(fmt.Errorf("supply --input and choose either --profile or --save, see --help"))
	}
	now := time.Now().UTC()
	if *asOf != "" {
		v, err := time.Parse(time.RFC3339Nano, *asOf)
		if err != nil {
			return fail(fmt.Errorf("invalid RFC3339 --as-of"))
		}
		now = v
	}
	var frozen *observe.Profile
	if *profile != "" {
		frozen = &observe.Profile{}
		if err := readObservation(*profile, frozen); err != nil {
			return fail(err)
		}
	}
	report := calibrationOutput{Version: cliVersion, Assumptions: []string{
		"1 GiB = 1024^3 bytes. Positive residual means observed memory exceeded prediction.",
		"Recording predictions include their own buffers. Missing predictions use only an explicitly supplied YAML baseline.",
		"Correction adds the frozen mean residual to each prediction with a zero floor. Stale after 30 days.",
	}}
	compare := func(path, cfg string, p *observe.Profile) (observe.Report, error) {
		var r observe.Recording
		if err := readObservation(path, &r); err != nil {
			return observe.Report{}, err
		}
		base := 0.0
		if err := r.Validate(); err != nil {
			return observe.Report{}, err
		}
		if cfg != "" {
			s, err := planner.New(cfg)
			if err != nil {
				return observe.Report{}, err
			}
			v, err := s.Evaluate(s.Initial)
			if err != nil {
				return observe.Report{}, err
			}
			if rev := s.Initial.Config.ModelRevision; rev != "" && rev != r.Scope.Revision {
				return observe.Report{}, fmt.Errorf("config and recording revision mismatch")
			}
			base = v.PeakVRAMGiB
			params := "provided"
			if v.ParamsEstimated {
				params = "estimated"
			}
			prompt := "provided or absent"
			if v.Prompt.Estimated {
				prompt = "heuristic"
			}
			report.Assumptions = append(report.Assumptions, fmt.Sprintf("%s YAML fallback %.4f GiB with %.4f GiB overhead (%.3f GiB + %g%% and extras), %.3fB parameters (%s), prompt %d tokens (%s).", r.Scope.Workload, base, v.OverheadGiB, v.OverheadFixedGiB, v.OverheadPct, v.ParamsB, params, v.Prompt.Tokens, prompt))
		}
		return observe.Compare(r, base, p, now)
	}
	a, err := compare(*input, *config, frozen)
	if err != nil {
		return fail(err)
	}
	report.Comparison = a
	if *holdout != "" {
		b, err := compare(*holdout, *holdConfig, &a.Profile)
		if err != nil {
			return fail(err)
		}
		if b.Mode != "held-out workload" || b.Scope.Workload == a.Scope.Workload {
			return fail(fmt.Errorf("holdout must have a different workload ID"))
		}
		report.Validation = &b
	}
	if *save != "" {
		if err := saveObservation(*save, a.Profile); err != nil {
			return fail(err)
		}
	}
	if *format == "json" {
		err = json.NewEncoder(out).Encode(report)
	} else {
		err = printComparison(out, report)
	}
	if err != nil {
		return fail(err)
	}
	return exitPass
}

func printComparison(w io.Writer, r calibrationOutput) error {
	var buf bytes.Buffer
	line := func(s string, args ...any) { fmt.Fprintf(&buf, s+"\n", args...) }
	line("kvgate %s / CALIBRATION / advisory", r.Version)
	for _, a := range []*observe.Report{&r.Comparison, r.Validation} {
		if a == nil {
			continue
		}
		p, s := a.Profile, a.Scope
		line("\n%s / %s %s / %s / %s / %s", a.Mode, s.Model, s.Revision, s.Engine, s.Hardware, s.Workload)
		line("Profile %s  age %.2f days  trained through %s", p.Scope.Workload, a.AgeDays, p.Last.Format(time.RFC3339Nano))
		line("Training %d/%d (%.1f%%)  offset %+.4f GiB  MAE %.4f GiB", p.Training.Used, p.Training.Total, p.Training.Coverage, p.Training.Bias, p.Training.MAE)
		line("Coverage %d/%d (%.1f%%)  MAE %.4f -> %.4f GiB  RMSE %.4f -> %.4f GiB", a.Raw.Used, a.Raw.Total, a.Raw.Coverage, a.Raw.MAE, a.Adjusted.MAE, a.Raw.RMSE, a.Adjusted.RMSE)
		line("Timestamp / predicted / observed / residual / adjusted residual (GiB)")
		for _, pair := range a.Pairs {
			line("%s  %.4f  %.4f  %+.4f  %+.4f", pair.At.Format(time.RFC3339Nano), pair.Predicted, pair.Observed, pair.Residual, pair.Error)
		}
		for _, s := range a.Warnings {
			line("  - %s", s)
		}
	}
	for _, s := range r.Assumptions {
		line("* %s", s)
	}
	_, err := buf.WriteTo(w)
	return err
}
