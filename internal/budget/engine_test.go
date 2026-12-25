package budget

import (
	"github.com/Yashraj-Jangra/kvgate/internal/config"
	"github.com/Yashraj-Jangra/kvgate/internal/engine"
	"github.com/Yashraj-Jangra/kvgate/internal/model"
	"github.com/Yashraj-Jangra/kvgate/internal/tokens"
	"testing"
)

func TestEngineReserves(t *testing.T) {
	s, err := model.LoadFile("../../testdata/llama3-8b.json")
	if err != nil {
		t.Fatal(err)
	}
	c := config.Config{VRAMGB: floatPtr(4), ParamsB: floatPtr(.536870912), MaxModelLen: 8192, OverheadGB: floatPtr(0)}
	c.ApplyDefaults()
	for _, p := range engine.List() {
		c.Engine = engine.Options{ID: p.ID, CommunicationGB: .25, DraftGB: 1, LoRAGB: .5, PrefixSharing: true}
		r, err := Evaluate(&c, s, tokens.Estimate{})
		if err != nil || r.PeakVRAMGiB != 3.75 || r.Engine.Version != p.Version || r.Passed == (p.ID == "vllm") {
			t.Fatal(p, r, err)
		}
		if !r.Passed && r.Findings[0].RuleID != "KVG008" {
			t.Fatal(r.Findings)
		}
	}
	c.Engine.ID = "invalid"
	if _, err := Evaluate(&c, s, tokens.Estimate{}); err == nil {
		t.Error("unrecognized engine")
	}
}
