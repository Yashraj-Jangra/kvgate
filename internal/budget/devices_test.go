package budget

import (
	"errors"
	"github.com/Yashraj-Jangra/kvgate/internal/config"
	"github.com/Yashraj-Jangra/kvgate/internal/model"
	"github.com/Yashraj-Jangra/kvgate/internal/tokens"
	"testing"
)

func TestDeviceLimits(t *testing.T) {
	s, err := model.LoadFile("../../testdata/llama3-8b.json")
	if err != nil {
		t.Fatal(err)
	}
	// 8 GiB weights, 1 GiB KV per sequence and 1 GiB reserved on GPU 0.
	c := config.Config{VRAMGB: floatPtr(6), GPUCount: 2, ParamsB: floatPtr(4.294967296), MaxModelLen: 8192, OverheadGB: floatPtr(0), DeviceWeightFractions: []float64{0.75, 0.25}, DeviceOverheadGB: []float64{1, 0}, OverheadUncertaintyGB: 1}
	c.ApplyDefaults()
	eval := func() *Result {
		r, err := Evaluate(&c, s, tokens.Estimate{})
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	r := eval()
	if r.PeakVRAMGiB != 10 || r.Hottest.PeakGiB != 7.5 || r.MaxSafeConcurr != 0 || r.Passed || r.Findings[0].RuleID != "KVG001" {
		t.Fatal(r)
	}
	c.CPUOffloadGB = 2
	c.CPUBudgetGB = floatPtr(1)
	r = eval()
	if r.Hottest.PeakGiB != 6 || r.MaxSafeConcurr != 1 || r.PeakHighGiB != 9 || r.Passed || r.Findings[0].RuleID != "KVG007" {
		t.Fatal(r)
	}
	c.CPUBudgetGB = floatPtr(2)
	if !eval().Passed {
		t.Fatal("equality should pass")
	}
	c.MaxVRAMPct = floatPtr(90)
	if eval().Findings[0].RuleID != "KVG002" {
		t.Fatal("device threshold")
	}
	c.CPUOffloadGB = 9
	if _, err = Evaluate(&c, s, tokens.Estimate{}); !errors.Is(err, ErrOffload) {
		t.Fatal(err)
	}
	c.DeviceWeightFractions = []float64{0.5, 0.2}
	if c.Validate() == nil {
		t.Fatal("weights silently lost")
	}
}
