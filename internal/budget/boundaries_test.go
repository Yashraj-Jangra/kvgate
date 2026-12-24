package budget

import (
	"github.com/Yashraj-Jangra/kvgate/internal/config"
	"github.com/Yashraj-Jangra/kvgate/internal/model"
	"github.com/Yashraj-Jangra/kvgate/internal/tokens"
	"math"
	"testing"
)

func TestGateBoundaries(t *testing.T) {
	s, err := model.LoadFile("../../testdata/llama3-8b.json")
	if err != nil {
		t.Fatal(err)
	}
	base := config.Config{ParamsB: floatPtr(.536870912), VRAMGB: floatPtr(2), OverheadGB: floatPtr(0), MaxModelLen: 8192}
	base.ApplyDefaults()
	check := func(c config.Config, n int, rule string) *Result {
		t.Helper()
		prompt, _ := tokens.FromExact(n)
		r, err := Evaluate(&c, s, prompt)
		if err != nil || r.Passed != (rule == "") || rule != "" && (len(r.Findings) != 1 || r.Findings[0].RuleID != rule) {
			t.Fatalf("want %s: %+v %v", rule, r, err)
		}
		return r
	}
	fit := check(base, 0, "")
	if fit.PeakVRAMGiB != 2 || fit.MaxSafeConcurr != 1 {
		t.Fatal(fit)
	}
	c := base
	c.Concurrency = 2
	fail := check(c, 0, "KVG001")
	repaired, err := Diff(fail, fit, floatPtr(0))
	if err != nil || !repaired.Passed || repaired.DeltaPeakPct >= 0 {
		t.Fatal(repaired, err)
	}
	c = base
	c.VRAMGB = floatPtr(4)
	c.MaxVRAMPct = floatPtr(50)
	check(c, 0, "")
	c.MaxVRAMPct = floatPtr(49)
	check(c, 0, "KVG002")
	c.MaxVRAMPct = nil
	c.OutputTokens = 1024
	check(c, 7168, "")
	check(c, 7169, "KVG003")
	c.MaxPromptTokens = intPtr(100)
	check(c, 100, "")
	check(c, 101, "KVG004")
	c = base
	c.MinConcurrency = intPtr(1)
	check(c, 0, "")
	c.MinConcurrency = intPtr(2)
	check(c, 0, "KVG005")
	c = base
	c.VRAMGB = floatPtr(4)
	c.Concurrency = 2
	larger := check(c, 0, "")
	for _, limit := range []*float64{nil, floatPtr(50), floatPtr(49), floatPtr(0)} {
		d, err := Diff(fit, larger, limit)
		if err != nil || d.Passed != (limit == nil || *limit >= 50) || !d.Passed && (len(d.Findings) != 1 || d.Findings[0].RuleID != "KVG006") {
			t.Fatal(d, err)
		}
	}
	same, err := Diff(fit, fit, floatPtr(0))
	if err != nil || !same.Passed || same.DeltaPeakPct != 0 {
		t.Fatal(same, err)
	}
	if _, err := Diff(fit, larger, floatPtr(math.NaN())); err == nil {
		t.Fatal("NaN threshold")
	}
	tiny := *fit
	tiny.PeakVRAMGiB = math.SmallestNonzeroFloat64
	if _, err := Diff(&tiny, larger, nil); err == nil {
		t.Fatal("infinite ratio")
	}
}
func FuzzBlockRound(f *testing.F) {
	f.Add(17, 16)
	f.Add(math.MaxInt, 2)
	f.Fuzz(func(t *testing.T, n, b int) {
		if n < 1 || b < 1 {
			return
		}
		got := BlockRound(n, b)
		if got == 0 && n > math.MaxInt-(b-1) {
			return
		}
		if got < n || got-n >= b || got%b != 0 || BlockRound(got, b) != got || BlockRound(n-1, b) > got {
			t.Fatal(n, b, got)
		}
	})
}
