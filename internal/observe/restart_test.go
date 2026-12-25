package observe

import (
	"strings"
	"testing"
)

func TestProcessRestart(t *testing.T) {
	a, err := Snapshot(strings.NewReader("process_start_time_seconds 1234\nvllm:generation_tokens_total 100"), stamp(0))
	if err != nil {
		t.Fatal(err)
	}
	b, err := Snapshot(strings.NewReader("process_start_time_seconds 2345\nvllm:generation_tokens_total 105"), stamp(1))
	if err != nil {
		t.Fatal(err)
	}
	r := Recording{Samples: []Sample{a, b}}
	if v := r.Intervals()[1]; !v.Reset || v.Rate != nil {
		t.Fatal(v)
	}
}
