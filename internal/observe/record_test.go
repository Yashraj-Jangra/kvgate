package observe

import (
	"strings"
	"testing"
	"time"
)

func stamp(i int) time.Time { return time.Date(2026, 12, 1, 0, 0, i, 0, time.UTC) }
func TestIntervals(t *testing.T) {
	r := Recording{Samples: []Sample{
		{At: stamp(0), Tokens: number(10), Preemptions: number(1), Sum: number(.25), Count: number(1)},
		{At: stamp(2), Tokens: number(110), Preemptions: number(3), Sum: number(.75), Count: number(3)},
		{At: stamp(3), Tokens: number(0), Preemptions: number(4), Sum: number(.8), Count: number(4)},
		{At: stamp(4), Tokens: number(10), Reset: true, TTFT: number(0)},
		{At: stamp(5), Memory: number(0)},
		{At: stamp(6), Tokens: number(100)},
	}}
	if err := r.Validate(); err != nil {
		t.Fatal(err)
	}
	a := r.Intervals()
	if a[0].Rate != nil || *a[1].Rate != 50 || *a[1].TTFT != .25 || *a[1].Preemptions != 2 || !a[2].Reset || a[2].Preemptions != nil || a[2].Rate != nil || a[2].TTFT != nil || a[3].Rate != nil || *a[3].TTFT != 0 || a[5].Rate != nil {
		t.Fatal(a)
	}
}
func TestRedaction(t *testing.T) {
	for _, s := range []string{`{"prompt":"private"}`, `{"samples":[],"secret":42}`, `{}{}`, strings.Repeat("x", MaxBytes+1)} {
		var r Recording
		if err := Decode(strings.NewReader(s), &r); err == nil || strings.Contains(err.Error(), "secret") {
			t.Fatal(err)
		}
	}
	for _, s := range []Sample{{At: stamp(1)}, {At: stamp(1), Waiting: number(.5)}, {At: stamp(1), Cache: number(101)}, {At: stamp(1), Sum: number(2)}, {Rate: number(1)}} {
		if (Recording{Samples: []Sample{s}}).Validate() == nil {
			t.Fatal(s)
		}
	}
}
