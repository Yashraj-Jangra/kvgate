package planner

import "testing"

func TestCatalogLayouts(t *testing.T) {
	s := example(t)
	// Elements per token across all layers, independently multiplied.
	expected := map[string]int64{"glm4-9b.json": 40 * 2 * 256, "kimi-k2.json": 61 * 576, "minimax-m2.json": 62 * 8 * 256, "qwen3-embedding-0.6b.json": 28 * 8 * 256, "qwen3-reranker-0.6b.json": 28 * 8 * 256}
	for i, m := range s.Models {
		want, ok := expected[m.File]
		if !ok {
			continue
		}
		if got := m.spec.KVElementsPerToken(); got != want {
			t.Errorf("%s: got %d want %d", m.File, got, want)
		}
		c := s.Initial
		c.Model = i
		c.Config.ParamsB = m.ParamsB
		c.Config.MaxModelLen = m.Context
		if _, err := s.Evaluate(c); err != nil {
			t.Error(err)
		}
		delete(expected, m.File)
	}
	if len(expected) > 0 {
		t.Fatal(expected)
	}
}
