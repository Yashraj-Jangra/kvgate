package report

import (
	"bytes"
	"github.com/Yashraj-Jangra/kvgate/internal/budget"
	"github.com/Yashraj-Jangra/kvgate/internal/config"
	"github.com/Yashraj-Jangra/kvgate/internal/model"
	"github.com/Yashraj-Jangra/kvgate/internal/tokens"
	"testing"
)

func TestEvidenceNeverOverridesBudget(t *testing.T) {
	s, err := model.LoadFile("../../testdata/llama3-8b.json")
	if err != nil {
		t.Fatal(err)
	}
	usable := 8.0
	c := config.Config{GPU: "h100-80gb", VRAMGB: &usable, MaxModelLen: 4096}
	c.ApplyDefaults()
	base, err := budget.Evaluate(&c, s, tokens.Estimate{})
	if err != nil {
		t.Fatal(err)
	}
	s.Revision = "rev123"
	s.Payload = &model.Payload{Bytes: 42, Format: "safetensors"}
	head, err := budget.Evaluate(&c, s, tokens.Estimate{})
	if err != nil || head.Passed || head.PeakVRAMGiB != base.PeakVRAMGiB {
		t.Fatal(head, err)
	}
	diff, err := budget.Diff(base, head, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, format := range []string{"table", "json", "markdown", "sarif"} {
		for _, compare := range []bool{false, true} {
			var prior string
			for i := 0; i < 2; i++ {
				var buf bytes.Buffer
				if compare {
					err = WriteDiff(&buf, diff, format)
				} else {
					err = WriteCheck(&buf, head, format)
				}
				if err != nil {
					t.Fatal(err)
				}
				for _, key := range []string{"Weight source", "42 bytes", "rev123", "usable", "1024^3"} {
					if !bytes.Contains(buf.Bytes(), []byte(key)) {
						t.Errorf("missing %s in %s", key, format)
					}
				}
				if i > 0 && prior != buf.String() {
					t.Error("unstable", format)
				}
				prior = buf.String()
			}
		}
	}
}
