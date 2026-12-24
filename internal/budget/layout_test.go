package budget

import (
	"path/filepath"
	"testing"

	"github.com/Yashraj-Jangra/kvgate/internal/config"
	"github.com/Yashraj-Jangra/kvgate/internal/model"
	"github.com/Yashraj-Jangra/kvgate/internal/tokens"
)

func TestHybridAndReplicatedCache(t *testing.T) {
	s, err := model.LoadFile(filepath.Join("..", "..", "testdata", "gpt-oss-20b.json"))
	if err != nil {
		t.Fatal(err)
	}
	c := config.Config{ParamsB: floatPtr(20.91), MaxModelLen: 8192}
	c.ApplyDefaults()
	// Each layer costs 8 * 2 * 64 * 2 = 2048 bytes per token.
	// 12 * (8192 + 128) * 2048 = 195 MiB. A 129-token prompt rounds
	// to 144 in full layers and stays at 128 for windowed layers.
	for _, tc := range []struct {
		tp, full          bool
		devices, replicas int
		seq, prompt       float64
	}{
		{false, false, 16, 1, 195, 6.375},
		{true, false, 4, 1, 195, 6.375},
		{true, false, 16, 2, 390, 12.75},
		{true, true, 16, 2, 768, 13.5},
	} {
		c.TensorParallel, c.FullKVCache, c.GPUCount = tc.tp, tc.full, tc.devices
		r, err := Evaluate(&c, s, tokens.Estimate{Tokens: 129})
		if err != nil {
			t.Fatal(err)
		}
		if r.KVPerSeqMiB != tc.seq || r.PromptKVPerSeqMiB != tc.prompt || r.KVReplication != tc.replicas {
			t.Errorf("%+v got %+v", tc, r)
		}
	}
	c.GPUCount = 3
	if _, err := Evaluate(&c, s, tokens.Estimate{}); err == nil {
		t.Fatal("accepted uneven tensor parallelism")
	}
}

func TestLatentCacheCopies(t *testing.T) {
	s, err := model.LoadFile(filepath.Join("..", "..", "testdata", "deepseek-v3-mla.json"))
	if err != nil {
		t.Fatal(err)
	}
	c := config.Config{ParamsB: floatPtr(671), MaxModelLen: 1024, GPUCount: 8, WeightDtype: "fp8"}
	c.ApplyDefaults()
	base, err := Evaluate(&c, s, tokens.Estimate{})
	if err != nil {
		t.Fatal(err)
	}
	c.TensorParallel = true
	tp, err := Evaluate(&c, s, tokens.Estimate{})
	if err != nil {
		t.Fatal(err)
	}
	if tp.KVReplication != 8 || tp.KVPerSeqMiB != base.KVPerSeqMiB*8 || tp.WeightGiB != base.WeightGiB || tp.TotalVRAMGiB != 640 {
		t.Fatalf("bad MLA replication %+v", tp)
	}
}

func TestDeviceCatalogue(t *testing.T) {
	seen := map[string]bool{}
	for _, p := range ListPresets() {
		got, ok := LookupPreset(p.Name)
		if seen[p.Name] || !ok || got != p || p.Label == "" || p.VRAMGiB <= 0 {
			t.Fatal(p)
		}
		seen[p.Name] = true
	}
	for id, want := range map[string]float64{"RTX5090-32GB": 32, "mi300x-192gb": 192, "h200-141gb": 141, "gaudi3-128gb": 128, "mi355x-288gb": 288} {
		p, ok := LookupPreset(id)
		if !ok || p.VRAMGiB != want {
			t.Errorf("%s = %v", id, p)
		}
	}
}
