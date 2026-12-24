package budget

import (
	"github.com/Yashraj-Jangra/kvgate/internal/config"
	"github.com/Yashraj-Jangra/kvgate/internal/model"
	"github.com/Yashraj-Jangra/kvgate/internal/tokens"
	"testing"
)

func TestGroupPadding(t *testing.T) {
	s, err := model.LoadFile("../../testdata/llama3-8b.json")
	if err != nil {
		t.Fatal(err)
	}
	c := config.Config{ParamsB: floatPtr(129e-9), WeightDtype: "int4", QuantGroupSize: 128, QuantScaleBytes: 2, QuantZeroBytes: 1, MaxModelLen: 32}
	c.ApplyDefaults()
	r, err := Evaluate(&c, s, tokens.Estimate{})
	// Two groups of 64 packed bytes, two scale bytes and one zero byte.
	if err != nil || r.WeightGiB*BytesPerGiB != 134 {
		t.Fatal(r, err)
	}
	c.WeightDtype = "bf16"
	if _, err := Evaluate(&c, s, tokens.Estimate{}); err == nil {
		t.Fatal("dense group")
	}
	c.WeightDtype = "int8"
	c.QuantGroupSize = 0
	if _, err := Evaluate(&c, s, tokens.Estimate{}); err == nil {
		t.Fatal("missing group")
	}
}
