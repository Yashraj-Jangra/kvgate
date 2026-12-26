package planner

import (
	"github.com/Yashraj-Jangra/kvgate/internal/budget"
	"testing"
)

func TestBuiltInAPIVerdicts(t *testing.T) {
	s, e := New("")
	if e != nil {
		t.Fatal(e)
	}
	q := apiRequest{Plan: apiPlan{Model: "llama3-8b"}}
	result, e := s.compute("check", q)
	if e != nil {
		t.Fatal(e)
	}
	expected, _ := s.Evaluate(s.Initial)
	if r := result.(*budget.Result); !r.Passed || r.PeakVRAMGiB != expected.PeakVRAMGiB {
		t.Fatal("default divergence")
	}
	q.Base = q.Plan
	q.Head = q.Plan
	limit := 1.0
	q.Base.Delta = &limit
	q.Head.Concurrency = 18
	d, e := s.compute("diff", q)
	if e != nil || d.(*budget.DiffResult).Passed {
		t.Fatal(e)
	}
	for _, op := range []string{"optimize", "simulate"} {
		if _, e = s.compute(op, q); e != nil {
			t.Fatal(e)
		}
	}
	q.Plan.Model = "../file"
	if _, e = s.compute("check", q); e == nil {
		t.Fatal("accepted filename")
	}
}
