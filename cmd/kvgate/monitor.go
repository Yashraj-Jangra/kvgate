package main

import (
	"bytes"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"strconv"
	"time"

	"github.com/Yashraj-Jangra/kvgate/internal/observe"
)

func readObservation(path string, dst any) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	return observe.Decode(f, dst)
}

// Keep user-supplied existing files intact, including symlink targets.
func saveObservation(path string, value any) error {
	b, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return err
	}
	if len(b)+1 > observe.MaxBytes {
		b, err = json.Marshal(value)
		if err != nil || len(b)+1 > observe.MaxBytes {
			return fmt.Errorf("recording exceeds 1 MiB, reduce the sample count")
		}
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	_, err = f.Write(append(b, '\n'))
	closed := f.Close()
	if err == nil {
		err = closed
	}
	if err != nil {
		os.Remove(path)
	}
	return err
}

func printMonitor(out io.Writer, r observe.Recording) error {
	var b bytes.Buffer
	fmt.Fprintf(&b, "kvgate %s / OBSERVED / Samples %d / 1 GiB = 1024^3 bytes\n", cliVersion, len(r.Samples))
	s := r.Scope
	for _, field := range [][2]string{
		{"Model", s.Model}, {"Revision", s.Revision}, {"Engine", s.Engine},
		{"Hardware", s.Hardware}, {"Workload", s.Workload},
	} {
		if field[1] != "" {
			fmt.Fprintln(&b, field[0], field[1])
		}
	}
	fmt.Fprintln(&b, "Timestamp  Memory GiB  Cache %  Waiting  Running  Preemptions (delta)  TTFT s  Output tok/s  Reset")
	rows := r.Intervals()
	n := func(v *float64) string {
		if v == nil {
			return "-"
		}
		return strconv.FormatFloat(*v, 'g', 6, 64)
	}
	for i, s := range r.Samples {
		v := rows[i]
		fmt.Fprintf(&b, "%s  %s  %s  %s  %s  %s  %s  %s  %t\n", s.At.Format(time.RFC3339Nano), n(s.Memory), n(s.Cache), n(s.Waiting), n(s.Running), n(v.Preemptions), n(v.TTFT), n(v.Rate), v.Reset)
	}
	fmt.Fprintln(&b, "- means unavailable. Adjacent counter deltas stop at reset boundaries.")
	_, err := b.WriteTo(out)
	return err
}

func runMonitor(args []string, out, stderr io.Writer) int {
	fs := flag.NewFlagSet("monitor", flag.ContinueOnError)
	fs.SetOutput(stderr)
	input := fs.String("input", "", "redacted JSON recording")
	snapshot := fs.String("snapshot", "", "single Prometheus text file")
	at := fs.String("at", "", "RFC3339 fallback timestamp for a saved snapshot")
	output := fs.String("output", "", "save normalized recording to a new JSON file")
	format := fs.String("format", "table", "table or json")
	endpoint := fs.String("url", "", "explicit HTTP(S) metrics endpoint (enables network access)")
	count := fs.Int("samples", 1, "number of live scrapes, up to 1024")
	interval := fs.Duration("interval", time.Second, "delay between live scrapes")
	timeout := fs.Duration("timeout", 5*time.Second, "per-scrape timeout")
	var scope observe.Scope
	fs.StringVar(&scope.Model, "model", "", "redacted model ID")
	fs.StringVar(&scope.Revision, "revision", "", "model revision")
	fs.StringVar(&scope.Engine, "engine", "", "engine ID with version")
	fs.StringVar(&scope.Hardware, "hardware", "", "hardware layout ID")
	fs.StringVar(&scope.Workload, "workload", "", "workload ID")
	fail := func(err error) int { fmt.Fprintln(stderr, "monitor:", err); return exitError }
	if err := fs.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return exitPass
		}
		return exitError
	}
	if fs.NArg() != 0 || (*format != "table" && *format != "json") {
		return fail(fmt.Errorf("use monitor --help for valid options"))
	}
	r := observe.Recording{Scope: scope}
	if err := scope.Validate(false); err != nil {
		return fail(err)
	}
	liveFlag := false
	fs.Visit(func(f *flag.Flag) {
		if f.Name == "samples" || f.Name == "interval" || f.Name == "timeout" {
			liveFlag = true
		}
	})
	if liveFlag && *endpoint == "" {
		return fail(fmt.Errorf("live options require --url"))
	}
	if *endpoint != "" {
		if *input != "" || *snapshot != "" || *at != "" {
			return fail(fmt.Errorf("choose an offline source or --url"))
		}
		samples, err := collectMetrics(context.Background(), *endpoint, *count, *interval, *timeout)
		if err != nil {
			return fail(err)
		}
		r.Samples = samples
	} else if *input != "" {
		if *snapshot != "" || *at != "" || scope != (observe.Scope{}) {
			return fail(fmt.Errorf("recordings already contain scope and timestamps, use --input alone"))
		}
		if err := readObservation(*input, &r); err != nil {
			return fail(err)
		}
	} else if *snapshot != "" {
		var when time.Time
		if *at != "" {
			t, err := time.Parse(time.RFC3339Nano, *at)
			if err != nil {
				return fail(fmt.Errorf("expected RFC3339 --at time"))
			}
			when = t
		}
		f, err := os.Open(*snapshot)
		if err != nil {
			return fail(err)
		}
		s, err := observe.Snapshot(f, when)
		f.Close()
		if err != nil {
			return fail(err)
		}
		r.Samples = []observe.Sample{s}
	} else {
		return fail(fmt.Errorf("choose --input, --snapshot or --url"))
	}
	if err := r.Validate(); err != nil {
		return fail(err)
	}
	rows := r.Intervals()
	for i, v := range rows {
		r.Samples[i].Reset = v.Reset
		r.Samples[i].TTFT = v.TTFT
		r.Samples[i].Rate = v.Rate
	}
	if *output != "" {
		if err := saveObservation(*output, r); err != nil {
			return fail(err)
		}
	}
	var err error
	if *format == "json" {
		err = json.NewEncoder(out).Encode(r)
	} else {
		err = printMonitor(out, r)
	}
	if err != nil {
		return fail(err)
	}
	return exitPass
}
