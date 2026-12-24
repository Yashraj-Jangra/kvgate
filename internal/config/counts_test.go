package config

import "testing"

func TestNullCounts(t *testing.T) {
	for _, field := range []string{"gpu_count", "concurrency", "block_size"} {
		if _, err := Parse([]byte(field+": null"), ""); err == nil {
			t.Error(field)
		}
	}
}
