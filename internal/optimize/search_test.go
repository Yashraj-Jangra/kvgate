package optimize

import (
	"github.com/Yashraj-Jangra/kvgate/internal/config"
	"github.com/Yashraj-Jangra/kvgate/internal/model"
	"github.com/Yashraj-Jangra/kvgate/internal/tokens"
	"testing"
)

func TestSearch(t *testing.T) {
	m, err := model.LoadFile("../../testdata/llama3-8b.json")
	if err != nil {
		t.Fatal(err)
	}
	c := config.Config{MaxModelLen: 4096, Concurrency: 2}
	c.ApplyDefaults()
	s := Space{GPUs: []string{"h100-80gb", "a100-80gb", "t4-16gb"}, Weights: []string{"int4", "bf16"}, KV: []string{"fp8", "bf16"}, Concurrency: []int{1, 2}, Contexts: []int{2048, 4096}, Counts: []int{1, 2}, Layouts: []string{"tp", "pooled"}}
	run := func() Search {
		r, err := Run(c, m, tokens.Estimate{}, s)
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	r := run()
	if len(r.Accepted)+len(r.Rejected) != 192 || len(r.Accepted) != 10 || r.Accepted[0].GPU != "a100-80gb" || r.Config.GPUCount != 2 {
		t.Fatalf("accepted %d rejected %d", len(r.Accepted), len(r.Rejected))
	}
	for _, x := range r.Accepted {
		if x.Context != 4096 || x.Concurrency != 2 || x.Weight != "bf16" || x.KV != "bf16" {
			t.Fatal(x)
		}
	}
	s.Prices = map[string]float64{"h100-80gb": 1, "a100-80gb": 3}
	s.Rank = "cost"
	if x := run().Accepted[0]; x.GPU != "h100-80gb" || x.Count != 1 {
		t.Fatal(x)
	}
	s.MinWeight = "int4"
	s.Rank = "precision"
	if x := run().Accepted[0]; x.Weight != "bf16" {
		t.Fatal(x)
	}
	s.Rank = "capacity"
	if x := run().Accepted[0]; x.Weight != "int4" {
		t.Fatal(x)
	}
	s.Counts = make([]int, 4097)
	if _, err := Run(c, m, tokens.Estimate{}, s); err == nil {
		t.Error("missing bound")
	}
}
