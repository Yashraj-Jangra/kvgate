package report

import (
	"encoding/json"
	"fmt"
	"html"
	"io"
	"net/url"
	"strings"
	"unicode"

	"github.com/Yashraj-Jangra/kvgate/internal/budget"
	"github.com/Yashraj-Jangra/kvgate/internal/version"
)

const (
	FormatTable    = "table"
	FormatJSON     = "json"
	FormatMarkdown = "markdown"
	FormatSARIF    = "sarif"

	sarifSchema = "https://json.schemastore.org/sarif-2.1.0.json"
	sarifVer    = "2.1.0"
	toolName    = "kvgate"
)

// ValidateFormat checks that format is one of table, json, markdown, or sarif.
func ValidateFormat(format string) (string, error) {
	f := strings.ToLower(strings.TrimSpace(format))
	if f == "" {
		return FormatTable, nil
	}
	switch f {
	case FormatTable, FormatJSON, FormatMarkdown, FormatSARIF:
		return f, nil
	default:
		return "", fmt.Errorf("unsupported format %q (expected: table, json, markdown, sarif)", format)
	}
}

// WriteCheck formats a single budget check result.
func WriteCheck(w io.Writer, res *budget.Result, format string) error {
	f, err := ValidateFormat(format)
	if err != nil {
		return err
	}
	switch f {
	case FormatTable:
		_, err = io.WriteString(w, renderCheckTable(res))
		return err
	case FormatJSON:
		return writeJSON(w, res)
	case FormatMarkdown:
		_, err = io.WriteString(w, renderCheckMarkdown(res))
		return err
	case FormatSARIF:
		return writeSARIF(w, "check", res.Findings, map[string]any{
			"inputs":       res.Inputs,
			"passed":       res.Passed,
			"peakVramGib":  res.PeakVRAMGiB,
			"totalVramGib": res.TotalVRAMGiB,
			"vramUsedPct":  res.VRAMUsedPct,
			"assumptions":  res.Assumptions,
		})
	default:
		return fmt.Errorf("unsupported format %q", format)
	}
}

// WriteDiff formats a base-vs-head budget diff result.
func WriteDiff(w io.Writer, diff *budget.DiffResult, format string) error {
	f, err := ValidateFormat(format)
	if err != nil {
		return err
	}
	switch f {
	case FormatTable:
		_, err = io.WriteString(w, renderDiffTable(diff))
		return err
	case FormatJSON:
		return writeJSON(w, diff)
	case FormatMarkdown:
		_, err = io.WriteString(w, renderDiffMarkdown(diff))
		return err
	case FormatSARIF:
		return writeSARIF(w, "diff", diff.Findings, map[string]any{
			"baseInputs": diff.Base.Inputs, "headInputs": diff.Head.Inputs,
			"passed":              diff.Passed,
			"deltaPeakGib":        diff.DeltaPeakGiB,
			"deltaPeakPct":        diff.DeltaPeakPct,
			"deltaMaxConcurrency": diff.DeltaMaxConcurrency,
			"assumptions":         diff.Assumptions,
		})
	default:
		return fmt.Errorf("unsupported format %q", format)
	}
}

func writeJSON(w io.Writer, v any) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(v)
}

func statusLabel(passed bool) string {
	if passed {
		return "PASS"
	}
	return "FAIL"
}

func renderCheckTable(r *budget.Result) string {
	var b strings.Builder
	fmt.Fprintf(&b, "kvgate check: %s\n", statusLabel(r.Passed))
	fmt.Fprintf(&b, "  Model           %s (%s, %dL, kv_heads=%d, head_dim=%d)\n",
		plain(r.ModelName), strings.ToUpper(r.AttentionType), r.NumLayers, r.NumKVHeads, r.HeadDim)
	paramsTag := " [provided]"
	if r.ParamsEstimated {
		paramsTag = " [estimated]"
	}
	fmt.Fprintf(&b, "  Weights         %.2f GiB (%.2fB params%s @ %s)\n",
		r.WeightGiB, r.ParamsB, paramsTag, r.WeightDtype)
	fmt.Fprintf(&b, "  GPU Budget      %.2f GiB (%s x%d)\n",
		r.TotalVRAMGiB, plain(r.GPULabel), r.GPUCount)
	fmt.Fprintf(&b, "  Sequence        eff=%d rounded=%d (max_model_len=%d, block_size=%d)\n",
		r.EffectiveSeqLen, r.RoundedSeqLen, r.MaxModelLen, r.BlockSize)
	if r.Prompt.Tokens > 0 || r.Prompt.Source != "" {
		tag := "exact"
		if r.Prompt.Method == "local-wordlevel" {
			tag = "WordLevel"
		}
		if r.Prompt.Estimated {
			tag = "est."
		}
		fmt.Fprintf(&b, "  Prompt          %d tokens (%s, KV/seq=%.1f MiB, remaining=%d)\n",
			r.Prompt.Tokens, tag, r.PromptKVPerSeqMiB, r.RemainingTokens)
	}
	fmt.Fprintf(&b, "  KV Cache        %.1f KiB/tok | %.1f MiB/seq | %.2f GiB @ conc=%d (%s)\n",
		r.KVPerTokenKiB, r.KVPerSeqMiB, r.KVTotalGiB, r.Concurrency, r.KVDtype)
	fmt.Fprintf(&b, "  Overhead Buffer %.2f GiB (fixed %.2f GiB + %.1f%% VRAM)\n",
		r.OverheadGiB, r.OverheadFixedGiB, r.OverheadPct)
	fmt.Fprintf(&b, "  Peak VRAM       %.2f / %.2f GiB (%.1f%% used, headroom %+.2f GiB)\n",
		r.PeakVRAMGiB, r.TotalVRAMGiB, r.VRAMUsedPct, r.HeadroomGiB)
	fmt.Fprintf(&b, "  Max Concurrency %d sequences at physical capacity\n", r.MaxSafeConcurr)
	if r.GPUCount > 1 || r.CPUWeightGiB > 0 {
		fmt.Fprintf(&b, "  Busiest GPU     #%d %.3f / %.3f GiB | CPU weights %.3f GiB\n", r.Hottest.Index, r.Hottest.PeakGiB, r.Hottest.CapacityGiB, r.CPUWeightGiB)
	}

	if len(r.Findings) > 0 {
		fmt.Fprintf(&b, "\nViolations:\n")
		for _, f := range r.Findings {
			fmt.Fprintf(&b, "  - [%s] %s\n", f.RuleID, f.Message)
		}
	}
	fmt.Fprintf(&b, "\nAssumptions:\n")
	for _, a := range r.Assumptions {
		fmt.Fprintf(&b, "  - %s\n", plain(a))
	}
	return b.String()
}

func renderDiffTable(d *budget.DiffResult) string {
	var b strings.Builder
	fmt.Fprintf(&b, "kvgate diff: %s\n", statusLabel(d.Passed))
	fmt.Fprintf(&b, "  %-22s %16s %16s %16s\n", "Metric", "Base", "Head", "Delta")
	fmt.Fprintf(&b, "  %-22s %16s %16s %16s\n", "----------------------", "----------------", "----------------", "----------------")
	fmt.Fprintf(&b, "  %-22s %16s %16s %16s\n", "Model", truncate(plain(d.Base.ModelName), 16), truncate(plain(d.Head.ModelName), 16), "-")
	fmt.Fprintf(&b, "  %-22s %16s %16s %16s\n", "Attention", strings.ToUpper(d.Base.AttentionType), strings.ToUpper(d.Head.AttentionType), "-")
	fmt.Fprintf(&b, "  %-22s %12.2f GiB %12.2f GiB %+12.2f GiB\n", "Weights", d.Base.WeightGiB, d.Head.WeightGiB, d.DeltaWeightGiB)
	fmt.Fprintf(&b, "  %-22s %12.1f MiB %12.1f MiB %+12.1f MiB\n", "KV / seq", d.Base.KVPerSeqMiB, d.Head.KVPerSeqMiB, d.DeltaKVPerSeqMiB)
	fmt.Fprintf(&b, "  %-22s %12.2f GiB %12.2f GiB %+12.2f GiB\n", "KV total", d.Base.KVTotalGiB, d.Head.KVTotalGiB, d.DeltaKVTotalGiB)
	fmt.Fprintf(&b, "  %-22s %12.2f GiB %12.2f GiB %+12.2f GiB\n", "Peak VRAM", d.Base.PeakVRAMGiB, d.Head.PeakVRAMGiB, d.DeltaPeakGiB)
	fmt.Fprintf(&b, "  %-22s %14.1f %% %14.1f %% %+13.1f pp\n", "Budget used", d.Base.VRAMUsedPct, d.Head.VRAMUsedPct, d.DeltaVRAMUsedPts)
	fmt.Fprintf(&b, "  %-22s %16d %16d %+16d\n", "Max safe conc.", d.Base.MaxSafeConcurr, d.Head.MaxSafeConcurr, d.DeltaMaxConcurrency)
	fmt.Fprintf(&b, "  %-22s %16d %16d %+16d\n", "Prompt tokens", d.Base.Prompt.Tokens, d.Head.Prompt.Tokens, d.DeltaPromptTokens)
	fmt.Fprintf(&b, "  %-22s %12.1f MiB %12.1f MiB %+12.1f MiB\n", "Prompt KV / seq", d.Base.PromptKVPerSeqMiB, d.Head.PromptKVPerSeqMiB, d.Head.PromptKVPerSeqMiB-d.Base.PromptKVPerSeqMiB)
	fmt.Fprintf(&b, "  %-22s %16d %16d %+16d\n", "Output reserve", d.Base.OutputTokens, d.Head.OutputTokens, d.Head.OutputTokens-d.Base.OutputTokens)
	fmt.Fprintf(&b, "  %-22s %16d %16d %+16d\n", "Remaining input", d.Base.RemainingTokens, d.Head.RemainingTokens, d.Head.RemainingTokens-d.Base.RemainingTokens)
	fmt.Fprintf(&b, "  Peak delta pct: %+.2f%%", d.DeltaPeakPct)
	if d.MaxVRAMDeltaPct != nil {
		fmt.Fprintf(&b, " (threshold: %.2f%%)", *d.MaxVRAMDeltaPct)
	}
	b.WriteByte('\n')

	if len(d.Findings) > 0 {
		fmt.Fprintf(&b, "\nViolations:\n")
		for _, f := range d.Findings {
			fmt.Fprintf(&b, "  - [%s] %s\n", f.RuleID, f.Message)
		}
	}
	fmt.Fprintf(&b, "\nAssumptions:\n")
	for _, a := range d.Assumptions {
		fmt.Fprintf(&b, "  - %s\n", plain(a))
	}
	return b.String()
}

func renderCheckMarkdown(r *budget.Result) string {
	var b strings.Builder
	fmt.Fprintf(&b, "### kvgate check: %s\n\n", statusLabel(r.Passed))
	b.WriteString("| Metric | Value |\n| --- | --- |\n")
	fmt.Fprintf(&b, "| Model | `%s` (%s, %dL, kv_heads=%d, head_dim=%d) |\n",
		markdown(r.ModelName), strings.ToUpper(r.AttentionType), r.NumLayers, r.NumKVHeads, r.HeadDim)
	fmt.Fprintf(&b, "| GPU budget | %.2f GiB (`%s` x%d) |\n", r.TotalVRAMGiB, markdown(r.GPULabel), r.GPUCount)
	fmt.Fprintf(&b, "| Weights | %.2f GiB (%.2fB @ `%s`) |\n", r.WeightGiB, r.ParamsB, r.WeightDtype)
	fmt.Fprintf(&b, "| KV cache | %.1f KiB/tok, %.1f MiB/seq, %.2f GiB total (conc=%d, `%s`) |\n",
		r.KVPerTokenKiB, r.KVPerSeqMiB, r.KVTotalGiB, r.Concurrency, r.KVDtype)
	fmt.Fprintf(&b, "| Overhead buffer | %.2f GiB (fixed %.2f GiB + %.1f%%) |\n",
		r.OverheadGiB, r.OverheadFixedGiB, r.OverheadPct)
	fmt.Fprintf(&b, "| Peak VRAM | **%.2f / %.2f GiB** (%.1f%% used, headroom %+.2f GiB) |\n",
		r.PeakVRAMGiB, r.TotalVRAMGiB, r.VRAMUsedPct, r.HeadroomGiB)
	fmt.Fprintf(&b, "| Max safe concurrency at physical capacity | %d |\n", r.MaxSafeConcurr)
	if r.GPUCount > 1 || r.CPUWeightGiB > 0 {
		fmt.Fprintf(&b, "| Busiest GPU | #%d %.3f / %.3f GiB |\n| CPU weights | %.3f GiB |\n", r.Hottest.Index, r.Hottest.PeakGiB, r.Hottest.CapacityGiB, r.CPUWeightGiB)
	}
	if r.Prompt.Tokens > 0 || r.Prompt.Source != "" {
		tag := "exact"
		if r.Prompt.Method == "local-wordlevel" {
			tag = "WordLevel"
		}
		if r.Prompt.Estimated {
			tag = "estimated"
		}
		fmt.Fprintf(&b, "| Prompt tokens | %d (%s, KV/seq %.1f MiB) |\n", r.Prompt.Tokens, tag, r.PromptKVPerSeqMiB)
	}
	if len(r.Findings) > 0 {
		b.WriteString("\n**Violations**\n")
		for _, f := range r.Findings {
			fmt.Fprintf(&b, "- `%s`: %s\n", f.RuleID, f.Message)
		}
	}
	b.WriteString("\n<details><summary>Assumptions</summary>\n\n")
	for _, a := range r.Assumptions {
		fmt.Fprintf(&b, "- %s\n", markdown(a))
	}
	b.WriteString("\n</details>\n")
	return b.String()
}

func renderDiffMarkdown(d *budget.DiffResult) string {
	var b strings.Builder
	fmt.Fprintf(&b, "### kvgate diff: %s\n\n", statusLabel(d.Passed))
	b.WriteString("| Metric | Base | Head | Delta |\n| --- | ---: | ---: | ---: |\n")
	fmt.Fprintf(&b, "| Model | `%s` | `%s` | - |\n", markdown(d.Base.ModelName), markdown(d.Head.ModelName))
	fmt.Fprintf(&b, "| Attention | %s | %s | - |\n", strings.ToUpper(d.Base.AttentionType), strings.ToUpper(d.Head.AttentionType))
	fmt.Fprintf(&b, "| Weights | %.2f GiB | %.2f GiB | %+.2f GiB |\n", d.Base.WeightGiB, d.Head.WeightGiB, d.DeltaWeightGiB)
	fmt.Fprintf(&b, "| KV / seq | %.1f MiB | %.1f MiB | %+.1f MiB |\n", d.Base.KVPerSeqMiB, d.Head.KVPerSeqMiB, d.DeltaKVPerSeqMiB)
	fmt.Fprintf(&b, "| KV total | %.2f GiB | %.2f GiB | %+.2f GiB |\n", d.Base.KVTotalGiB, d.Head.KVTotalGiB, d.DeltaKVTotalGiB)
	fmt.Fprintf(&b, "| Peak VRAM | %.2f GiB | %.2f GiB | **%+.2f GiB (%+.2f%%)** |\n",
		d.Base.PeakVRAMGiB, d.Head.PeakVRAMGiB, d.DeltaPeakGiB, d.DeltaPeakPct)
	fmt.Fprintf(&b, "| Budget used | %.1f%% | %.1f%% | %+.1f pp |\n",
		d.Base.VRAMUsedPct, d.Head.VRAMUsedPct, d.DeltaVRAMUsedPts)
	fmt.Fprintf(&b, "| Max safe concurrency | %d | %d | %+d |\n",
		d.Base.MaxSafeConcurr, d.Head.MaxSafeConcurr, d.DeltaMaxConcurrency)
	fmt.Fprintf(&b, "| Prompt tokens | %d | %d | %+d |\n",
		d.Base.Prompt.Tokens, d.Head.Prompt.Tokens, d.DeltaPromptTokens)
	fmt.Fprintf(&b, "| Prompt KV / seq | %.1f MiB | %.1f MiB | %+.1f MiB |\n", d.Base.PromptKVPerSeqMiB, d.Head.PromptKVPerSeqMiB, d.Head.PromptKVPerSeqMiB-d.Base.PromptKVPerSeqMiB)
	fmt.Fprintf(&b, "| Output reserve | %d | %d | %+d |\n", d.Base.OutputTokens, d.Head.OutputTokens, d.Head.OutputTokens-d.Base.OutputTokens)
	fmt.Fprintf(&b, "| Remaining input | %d | %d | %+d |\n", d.Base.RemainingTokens, d.Head.RemainingTokens, d.Head.RemainingTokens-d.Base.RemainingTokens)

	if len(d.Findings) > 0 {
		b.WriteString("\n**Violations**\n")
		for _, f := range d.Findings {
			fmt.Fprintf(&b, "- `%s`: %s\n", f.RuleID, f.Message)
		}
	}
	b.WriteString("\n<details><summary>Assumptions</summary>\n\n")
	for _, a := range d.Assumptions {
		fmt.Fprintf(&b, "- %s\n", markdown(a))
	}
	b.WriteString("\n</details>\n")
	return b.String()
}

type sarifLog struct {
	Schema  string     `json:"$schema"`
	Version string     `json:"version"`
	Runs    []sarifRun `json:"runs"`
}

type sarifRun struct {
	Tool       sarifTool      `json:"tool"`
	Results    []sarifResult  `json:"results"`
	Properties map[string]any `json:"properties,omitempty"`
}

type sarifTool struct {
	Driver sarifDriver `json:"driver"`
}

type sarifDriver struct {
	Name           string      `json:"name"`
	Version        string      `json:"version"`
	InformationURI string      `json:"informationUri"`
	Rules          []sarifRule `json:"rules"`
}

type sarifRule struct {
	ID               string       `json:"id"`
	ShortDescription sarifMessage `json:"shortDescription"`
}

type sarifResult struct {
	Locations []map[string]any `json:"locations,omitempty"`
	RuleID    string           `json:"ruleId"`
	Level     string           `json:"level"`
	Message   sarifMessage     `json:"message"`
}

type sarifMessage struct {
	Text string `json:"text"`
}

func knownRules() []sarifRule {
	return []sarifRule{
		{ID: "KVG001", ShortDescription: sarifMessage{Text: "Peak VRAM exceeds GPU budget"}},
		{ID: "KVG002", ShortDescription: sarifMessage{Text: "VRAM utilization exceeds max_vram_pct"}},
		{ID: "KVG003", ShortDescription: sarifMessage{Text: "Prompt plus output tokens exceed max_model_len"}},
		{ID: "KVG004", ShortDescription: sarifMessage{Text: "Prompt tokens exceed max_prompt_tokens"}},
		{ID: "KVG005", ShortDescription: sarifMessage{Text: "Max safe concurrency is below min_concurrency"}},
		{ID: "KVG006", ShortDescription: sarifMessage{Text: "Peak VRAM regression exceeds max_vram_delta_pct"}},
		{ID: "KVG008", ShortDescription: sarifMessage{Text: "Engine allocation limit exceeded"}},
		{ID: "KVG007", ShortDescription: sarifMessage{Text: "Offloaded weights exceed host memory budget"}},
	}
}

func writeSARIF(w io.Writer, mode string, findings []budget.Finding, props map[string]any) error {
	props["mode"] = mode
	results := make([]sarifResult, 0, len(findings))
	for _, f := range findings {
		results = append(results, sarifResult{
			RuleID:  f.RuleID,
			Level:   "error",
			Message: sarifMessage{Text: f.Message},
		})
	}
	return renderSARIF(w, results, props)
}

type GateTarget struct {
	Name, Path string
	Result     *budget.Result
	Growth     *float64
}

// WriteGateSARIF keeps one driver for the entire batch and links findings to YAML.
func WriteGateSARIF(w io.Writer, targets []GateTarget, passed bool) error {
	results := []sarifResult{}
	props := map[string]any{"mode": "gate", "passed": passed, "units": "1 GiB = 1024^3 bytes", "targets": targets}
	for _, t := range targets {
		uri := (&url.URL{Path: t.Path}).String()
		loc := map[string]any{"physicalLocation": map[string]any{"artifactLocation": map[string]string{"uri": uri}, "region": map[string]int{"startLine": 1}}}
		for _, f := range t.Result.Findings {
			results = append(results, sarifResult{RuleID: f.RuleID, Level: "error", Message: sarifMessage{Text: t.Name + " · " + f.Message}, Locations: []map[string]any{loc}})
		}
	}
	return renderSARIF(w, results, props)
}

func renderSARIF(w io.Writer, results []sarifResult, props map[string]any) error {
	doc := sarifLog{
		Schema:  sarifSchema,
		Version: sarifVer,
		Runs: []sarifRun{
			{
				Tool: sarifTool{
					Driver: sarifDriver{
						Name:           toolName,
						Version:        version.Current,
						InformationURI: "https://github.com/Yashraj-Jangra/kvgate",
						Rules:          knownRules(),
					},
				},
				Results:    results,
				Properties: props,
			},
		},
	}
	return writeJSON(w, doc)
}

func plain(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, s)
}
func markdown(s string) string {
	return strings.NewReplacer("|", "&#124;", "`", "&#96;", "[", "&#91;", "]", "&#93;", "\\", "&#92;").Replace(html.EscapeString(plain(s)))
}
func truncate(s string, limit int) string {
	runes := []rune(s)
	if len(runes) <= limit {
		return s
	}
	if limit <= 3 {
		return string(runes[:max(0, limit)])
	}
	return string(runes[:limit-3]) + "..."
}
