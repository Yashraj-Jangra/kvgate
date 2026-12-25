package planner

import (
	"bufio"
	"fmt"
	"io"
	"math"
	"strconv"
	"strings"
	"unicode"
)

// Terminal uses cooked input so it also works over pipes, SSH and ordinary
// Windows consoles without platform-specific terminal dependencies.
func (s *Session) Terminal(input io.Reader, out io.Writer, color bool) (bool, error) {
	scan := bufio.NewScanner(input)
	state := s.Initial
	var base *Scenario
	page, notice := "plan", ""
	for {
		a, err := s.Analyze(state, base)
		if err != nil {
			return false, err
		}
		if err := s.draw(out, state, a, page, notice, color); err != nil {
			return false, err
		}
		passed := a.Result.Passed && (a.Diff == nil || a.Diff.Passed)
		if !scan.Scan() {
			return passed, scan.Err()
		}
		cmd := strings.ToLower(strings.TrimSpace(scan.Text()))
		notice = ""
		switch cmd {
		case "quit", "exit", "q":
			return passed, nil
		case "plan", "simulate", "help", "gpus", "precision", "models", "notes", "yaml":
			page = cmd
		case "reset":
			state = s.Initial
			base = nil
			page = "plan"
		case "pin":
			copy := state
			base = &copy
			notice = "Baseline pinned."
		case "unpin":
			base = nil
		case "fit":
			if a.Fit > 0 {
				state.Config.Concurrency = a.Fit
				page = "plan"
			} else if passed {
				notice = "The current request count already passes."
			} else {
				notice = "Reducing requests alone cannot resolve this failure."
			}
		case "restore":
			if base == nil {
				notice = "Pin a baseline first."
			} else {
				state = *base
				page = "plan"
			}
		case "":
		default:
			next := state
			err := s.change(&next, cmd)
			if err == nil {
				_, err = s.Analyze(next, base)
			}
			if err != nil {
				notice = err.Error()
			} else {
				state = next
				page = "plan"
			}
		}
	}
}

func (s *Session) change(next *Scenario, cmd string) error {
	parts := strings.Fields(cmd)
	c := &next.Config
	if cmd == "+" {
		c.Concurrency++
		return nil
	}
	if cmd == "-" {
		c.Concurrency--
		return nil
	}
	if len(parts) != 2 {
		return fmt.Errorf("enter a setting and value, or type help")
	}
	key, value := parts[0], parts[1]
	n, err := strconv.Atoi(value)
	switch key {
	case "tp", "fullkv":
		if value != "on" && value != "off" {
			return fmt.Errorf("use %s on or %s off", key, key)
		}
		if key == "tp" {
			c.TensorParallel = value == "on"
		} else {
			c.FullKVCache = value == "on"
		}
	case "gpu":
		c.GPU = value
		c.VRAMGB = nil
	case "weights":
		c.WeightDtype = value
	case "kv":
		c.KVDtype = value
	case "prompt":
		if value == "auto" {
			c.PromptTokens = nil
			return nil
		}
		if err != nil {
			return err
		}
		c.PromptTokens = &n
	case "overhead", "vram", "limit", "params":
		f, err := strconv.ParseFloat(value, 64)
		if err != nil {
			return err
		}
		switch key {
		case "overhead":
			c.OverheadGB = &f
		case "vram":
			c.VRAMGB = &f
			c.GPU = ""
		case "limit":
			c.MaxVRAMPct = &f
		case "params":
			c.ParamsB = &f
		}
	default:
		if err != nil {
			return fmt.Errorf("expected a whole number, type help for commands")
		}
		switch key {
		case "model":
			if n < 1 || n > len(s.Models) {
				return fmt.Errorf("choose a model number from models")
			}
			next.Model = n - 1
			entry := s.Models[next.Model]
			c.ParamsB, c.MaxModelLen, c.ModelConfig = entry.ParamsB, entry.Context, entry.File
		case "context":
			if n < 1 {
				return fmt.Errorf("context must be positive")
			}
			c.MaxModelLen = n
		case "requests", "conc":
			c.Concurrency = n
		case "output":
			c.OutputTokens = n
		case "count":
			c.GPUCount = n
		case "block":
			c.BlockSize = n
		default:
			return fmt.Errorf("unknown command, type help")
		}
	}
	return nil
}

func plain(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, s)
}

func (s *Session) draw(out io.Writer, state Scenario, a *Analysis, page, notice string, color bool) error {
	r := a.Result
	var b strings.Builder
	print := func(format string, args ...any) { fmt.Fprintf(&b, format, args...) }
	if color {
		b.WriteString("\033[2J\033[H")
	}
	paint := func(code, s string) string {
		if color {
			return "\033[" + code + "m" + s + "\033[0m"
		}
		return s
	}
	status := func(ok bool) string {
		if ok {
			return paint("32;1", "PASS")
		}
		return paint("31;1", "FAIL")
	}
	if color {
		print("%s ", paint("92;1", "[o.o]"))
	}
	print("%s    %s    %s   /   %d x %s\n", paint("96;1", "KVGATE"), status(r.Passed), plain(s.Models[state.Model].Name), r.GPUCount, plain(r.GPULabel))
	print("Peak %.2f / %.2f GiB   %.1f%% used   Headroom %+.2f GiB   Max %d requests\n", r.PeakVRAMGiB, r.TotalVRAMGiB, r.VRAMUsedPct, r.HeadroomGiB, r.MaxSafeConcurr)
	if r.GPUCount > 1 || r.CPUWeightGiB > 0 {
		print("Busiest GPU #%d  %.2f / %.2f GiB   CPU weights %.2f GiB\n", r.Hottest.Index, r.Hottest.PeakGiB, r.Hottest.CapacityGiB, r.CPUWeightGiB)
	}
	scale := max(r.TotalVRAMGiB, r.PeakVRAMGiB)
	cells := func(v float64) int { return int(math.Round(60 * v / scale)) }
	w, k, total := cells(r.WeightGiB), cells(r.WeightGiB+r.KVTotalGiB), cells(r.PeakVRAMGiB)
	print("[%s%s%s%s]\n", paint("35", strings.Repeat("W", w)), paint("36", strings.Repeat("K", k-w)), paint("33", strings.Repeat("O", total-k)), strings.Repeat(".", 60-total))
	source := "provided"
	if r.ParamsEstimated {
		source = "estimated"
	}
	method := "none"
	if r.Prompt.Estimated {
		method = "heuristic"
	} else if r.Prompt.Source != "" {
		method = "exact"
		if r.Prompt.Method == "local-wordlevel" {
			method = "WordLevel"
		}
	}
	print("W %.2f GiB %s (%.2fB %s)   K %.2f GiB %s   O %.2f GiB\n", r.WeightGiB, r.WeightDtype, r.ParamsB, source, r.KVTotalGiB, r.KVDtype, r.OverheadGiB)
	print("1 GiB = 1024^3 bytes   Overhead buffer %.2f GiB + %.1f%% of capacity\n", r.OverheadFixedGiB, r.OverheadPct)
	print("Context %d   Requests %d   Prompt %d (%s)   Output %d   Left %d\n", r.MaxModelLen, r.Concurrency, r.Prompt.Tokens, method, r.OutputTokens, r.RemainingTokens)
	findings := r.Findings
	if a.Diff != nil {
		d := a.Diff
		print("vs pinned   %s   Peak %+.2f GiB (%+.1f%%)   Max requests %+d\n", status(d.Passed), d.DeltaPeakGiB, d.DeltaPeakPct, d.DeltaMaxConcurrency)
		findings = d.Findings
	}
	for _, f := range findings {
		print("%s   %s\n", f.RuleID, f.Message)
	}
	if a.Fit > 0 {
		print("Type fit to reduce concurrency to %d and pass all active gates.\n", a.Fit)
	}
	print("\n")
	switch page {
	case "models":
		for i, m := range s.Models {
			print("  %d   %s\n", i+1, plain(m.Name))
		}
		print("Choose with model NUMBER\n")
	case "gpus", "precision":
		rows, key := a.GPUs, "gpu"
		if page == "precision" {
			rows, key = a.Precisions, "weights"
		}
		print("  %-19s %12s %12s %10s   Gate\n", key, "Peak GiB", "Total GiB", "Max req.")
		for _, row := range rows {
			print("  %-19s %12.2f %12.2f %10d   %s\n", row.Name, row.Peak, row.Capacity, row.Max, status(row.Passed))
		}
	case "simulate":
		for _, line := range s.preview(state, 78) {
			print("%s\n", line)
		}
	case "help":
		print("Edit by typing a command and pressing Enter. Examples\n" +
			"  model 2          gpu l4-24gb     count 1         vram 32\n" +
			"  weights int4     kv fp8          context 4096    requests 8\n" +
			"  overhead 2.5     output 512      block 16        params 8\n" +
			"  prompt 128       prompt auto     limit 90        + or -\n" +
			"  tp on/off        fullkv on/off   pin / restore / unpin\n" +
			"  fit    simulate    reset    notes    yaml    plan    quit\n")
	case "notes":
		for _, line := range r.Assumptions {
			print("  %s\n", plain(line))
		}
	case "yaml":
		data, err := s.YAML(state)
		if err != nil {
			return err
		}
		b.Write(data)
	default:
		print("Full %d   Windowed %d   TP %t   KV copies %d\n", r.FullLayers, r.SlidingLayers, r.TensorParallel, r.KVReplication)
		print("%s   %d layers   %.1f KiB/token   %.1f MiB/request   Block %d\n", strings.ToUpper(r.AttentionType), r.NumLayers, r.KVPerTokenKiB, r.KVPerSeqMiB, r.BlockSize)
		print("Try  requests 8   |   weights int4   |   context 4096   |   + / -\n")
	}
	print("\n%s\n", paint("36", "plan   models   gpus   precision   simulate   pin   restore   reset   help   q"))
	if notice != "" {
		print("%s\n", plain(notice))
	}
	print("> ")
	_, err := io.WriteString(out, b.String())
	return err
}
