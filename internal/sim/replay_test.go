package sim

import (
	"reflect"
	"testing"
)

func TestPressure(t *testing.T) {
	q := Request{Prompt: 2, Output: 4}
	trace := []Request{q, q}
	p := Profile{Steps: 5, Batch: 2, Queue: 2, Decode: 2, Preempt: true}
	a, err := Run(fixture(), nil, p, trace)
	// Step 0 holds two 4 GiB requests. At step 1 the first grows
	// to 6 GiB, so the second must restart and finish at step 3.
	if err != nil || a.Peak != 8 || a.Preempted != 1 || a.MaxBlocked != 1 || a.Finished != 2 || !a.Passed || a.Timeline[0].Pressure != 80 {
		t.Fatal(a, err)
	}
	p.Preempt = false
	b, _ := Run(fixture(), nil, p, trace)
	if !b.Passed || b.Peak != 6 || b.Preempted != 0 || b.BlockedSteps != 2 {
		t.Fatal(b)
	}
	p.Queue = 0
	b, _ = Run(fixture(), nil, p, trace)
	if b.QueueFull != 1 || b.Passed {
		t.Fatal(b)
	}
	p.FragmentPct = 50
	b, _ = Run(fixture(), nil, p, trace)
	if b.TooLarge != 2 || b.Passed {
		t.Fatal(b)
	}
}
func TestSessionAndSharing(t *testing.T) {
	q := Request{Prompt: 4, Output: 2, PrefixID: 1, Prefix: 3}
	p := Profile{Steps: 3, Batch: 2, Queue: 2, Decode: 2, Share: true, Retain: 1}
	a, err := Run(fixture(), nil, p, []Request{q, q})
	if err != nil || a.Peak != 10 || a.Hits != 1 || a.Evicted != 1 || a.Timeline[1].KV != 2 {
		t.Fatal(a, err)
	}
	q.Session = 1
	b, _ := Run(fixture(), nil, p, []Request{q, q})
	if b.Peak != 6 || b.MaxBlocked != 1 || b.Hits != 1 {
		t.Fatal(b)
	}
	p.Steps = 1
	b, _ = Run(fixture(), nil, p, []Request{q, q})
	if b.Passed || b.Unfinished != 1 {
		t.Fatal(b)
	}
}
func TestRepeat(t *testing.T) {
	p, g := Defaults()
	q, _ := g.Generate()
	r := fixture()
	r.MaxModelLen = 8192
	r.KVPerTokenKiB = 128
	a, err := Run(r, nil, p, q)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := Run(r, nil, p, q)
	if !reflect.DeepEqual(a, b) || a.Finished+a.Unfinished+a.Rejected != len(q) {
		t.Fatal("unstable replay")
	}
}
