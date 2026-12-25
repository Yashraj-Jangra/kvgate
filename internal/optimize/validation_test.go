package optimize

import (
	"math"
	"strings"
	"testing"

	"github.com/Yashraj-Jangra/kvgate/internal/config"
	"github.com/Yashraj-Jangra/kvgate/internal/model"
	"github.com/Yashraj-Jangra/kvgate/internal/tokens"
)

func TestInvalidWorkloadAndRejectedNotes(t *testing.T) {
	m, err := model.LoadFile("../../testdata/llama3-8b.json")
	if err != nil {
		t.Fatal(err)
	}
	c := config.Config{MaxModelLen: 8192}
	c.ApplyDefaults()
	p := tokens.EstimateString("hello")
	rejected, err := Run(c, m, p, Space{Weights: []string{"int4"}})
	if err != nil || len(rejected.Accepted) != 0 || !strings.Contains(rejected.Notes, "heuristic") || !strings.Contains(rejected.Notes, "estimated") {
		t.Fatal(err, rejected.Notes)
	}
	c.GPU = "typo"
	if _, err = Run(c, m, p, Space{}); err == nil {
		t.Error("invalid preset ignored")
	}
	c.GPU = "h100-80gb"
	c.OutputTokens = math.MaxInt
	if _, err = Run(c, m, p, Space{}); err == nil {
		t.Error("prompt overflow ignored")
	}
}
