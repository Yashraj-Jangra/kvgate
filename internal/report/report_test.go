package report

import (
	"bytes"
	"encoding/json"
	"io"
	"strings"
	"testing"

	"github.com/Yashraj-Jangra/kvgate/internal/budget"
	"github.com/Yashraj-Jangra/kvgate/internal/tokens"
)

func sampleResult(passed bool) *budget.Result {
	r := &budget.Result{
		ModelName:        "LlamaForCausalLM",
		AttentionType:    "gqa",
		NumLayers:        32,
		NumKVHeads:       8,
		HeadDim:          128,
		GPULabel:         "h100-80gb",
		GPUCount:         1,
		TotalVRAMGiB:     80,
		ParamsB:          8.03,
		ParamsEstimated:  true,
		WeightDtype:      "bf16",
		KVDtype:          "bf16",
		WeightGiB:        14.96,
		KVPerTokenKiB:    128,
		KVPerSeqMiB:      1024,
		KVPerSeqGiB:      1,
		KVTotalGiB:       16,
		OverheadGiB:      2.5,
		OverheadFixedGiB: 2.5,
		PeakVRAMGiB:      33.46,
		HeadroomGiB:      46.54,
		VRAMUsedPct:      41.8,
		MaxModelLen:      8192,
		EffectiveSeqLen:  8192,
		RoundedSeqLen:    8192,
		BlockSize:        16,
		Concurrency:      16,
		MaxSafeConcurr:   62,
		Prompt:           tokens.Estimate{Tokens: 42, Estimated: true, Label: tokens.HeuristicLabel, Source: "p.txt"},
		Passed:           passed,
		Assumptions:      []string{"Units: binary GiB (1 GiB = 1024^3 bytes)."},
	}
	if !passed {
		r.Findings = []budget.Finding{{RuleID: "KVG001", Message: "peak VRAM exceeds GPU budget"}}
	}
	return r
}

func TestWriteCheckFormats(t *testing.T) {
	res := sampleResult(false)

	var tableBuf bytes.Buffer
	if err := WriteCheck(&tableBuf, res, FormatTable); err != nil {
		t.Fatalf("table error: %v", err)
	}
	for _, want := range []string{"kvgate check: FAIL", "KVG001", "Assumptions:", "binary GiB"} {
		if !strings.Contains(tableBuf.String(), want) {
			t.Errorf("table missing %q:\n%s", want, tableBuf.String())
		}
	}

	var mdBuf bytes.Buffer
	if err := WriteCheck(&mdBuf, res, FormatMarkdown); err != nil {
		t.Fatalf("markdown error: %v", err)
	}
	if !strings.Contains(mdBuf.String(), "### kvgate check: FAIL") || !strings.Contains(mdBuf.String(), "<details><summary>Assumptions</summary>") {
		t.Errorf("unexpected markdown:\n%s", mdBuf.String())
	}

	var jsonBuf bytes.Buffer
	if err := WriteCheck(&jsonBuf, res, FormatJSON); err != nil {
		t.Fatalf("json error: %v", err)
	}
	var decoded budget.Result
	if err := json.Unmarshal(jsonBuf.Bytes(), &decoded); err != nil {
		t.Fatalf("invalid json output: %v", err)
	}
	if decoded.Passed || decoded.ModelName != "LlamaForCausalLM" {
		t.Errorf("unexpected decoded json: %+v", decoded)
	}

	var sarifBuf bytes.Buffer
	if err := WriteCheck(&sarifBuf, res, FormatSARIF); err != nil {
		t.Fatalf("sarif error: %v", err)
	}
	var sDoc sarifLog
	if err := json.Unmarshal(sarifBuf.Bytes(), &sDoc); err != nil {
		t.Fatalf("invalid sarif json: %v", err)
	}
	if sDoc.Version != "2.1.0" || len(sDoc.Runs) != 1 || len(sDoc.Runs[0].Results) != 1 {
		t.Errorf("unexpected sarif structure: %+v", sDoc)
	}
	if sDoc.Runs[0].Results[0].RuleID != "KVG001" {
		t.Errorf("sarif ruleId = %q, want KVG001", sDoc.Runs[0].Results[0].RuleID)
	}
}

func TestWriteDiffFormats(t *testing.T) {
	base := sampleResult(true)
	head := sampleResult(false)
	head.PeakVRAMGiB = 45.0
	delta := 5.0
	diff, err := budget.Diff(base, head, &delta)
	if err != nil {
		t.Fatalf("Diff error: %v", err)
	}
	for _, format := range []string{FormatTable, FormatMarkdown, FormatJSON, FormatSARIF} {
		var buf bytes.Buffer
		if err := WriteDiff(&buf, diff, format); err != nil {
			t.Fatalf("WriteDiff(%s) error: %v", format, err)
		}
		switch format {
		case FormatTable:
			if !strings.HasPrefix(buf.String(), "kvgate diff: FAIL\n") || !strings.Contains(buf.String(), "  - [KVG001] peak VRAM exceeds GPU budget\n") {
				t.Error(buf.String())
			}
		case FormatMarkdown:
			if !strings.Contains(buf.String(), "| Prompt tokens | 42 | 42 | +0 |\n| Prompt KV / seq | 0.0 MiB | 0.0 MiB | +0.0 MiB |\n") {
				t.Error(buf.String())
			}
		case FormatJSON:
			var got budget.DiffResult
			if err := json.Unmarshal(buf.Bytes(), &got); err != nil || got.Passed || len(got.Findings) != 2 || got.Findings[1].RuleID != "KVG006" {
				t.Error(got, err)
			}
		case FormatSARIF:
			var got sarifLog
			if err := json.Unmarshal(buf.Bytes(), &got); err != nil || len(got.Runs) != 1 || len(got.Runs[0].Results) != 2 || got.Runs[0].Results[0].RuleID != "KVG001" {
				t.Error(got, err)
			}
		}
		if WriteDiff(failingWriter{}, diff, format) == nil || WriteCheck(failingWriter{}, head, format) == nil {
			t.Error("writer error lost", format)
		}
	}
}

type failingWriter struct{}

func (failingWriter) Write([]byte) (int, error) { return 0, io.ErrClosedPipe }

func TestReportLabels(t *testing.T) {
	r := sampleResult(true)
	r.ModelName = "名|`\n<script>\x1b"
	r.GPULabel = r.ModelName
	r.Assumptions = append(r.Assumptions, r.ModelName)
	s := renderCheckMarkdown(r)
	if strings.Contains(s, "<script>") || strings.Contains(s, "名|") || strings.Contains(s, "\x1b") {
		t.Error(s)
	}
	if truncate("名名名名名名", 5) != "名名..." {
		t.Error("invalid truncation")
	}
}
