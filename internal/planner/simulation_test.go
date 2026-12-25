package planner

import (
	"bytes"
	"encoding/json"
	"github.com/Yashraj-Jangra/kvgate/internal/sim"
	"testing"
)

func TestSimulationInputs(t *testing.T) {
	s, err := New("")
	if err != nil {
		t.Fatal(err)
	}
	x := DefaultExperiment()
	a, err := s.Simulate(s.Initial, x)
	if err != nil || !a.Passed || a.Replay.Finished != 60 || len(a.Alternatives) != 3 || a.Saved == nil || *a.Saved < 7 || a.Costs[0].Million != nil {
		t.Fatal(a, err)
	}
	b, _ := s.Simulate(s.Initial, x)
	one, _ := json.Marshal(a)
	two, _ := json.Marshal(b)
	if len(one) == 0 || !bytes.Equal(one, two) || bytes.Contains(one, []byte("system-prompt-base.txt")) {
		t.Fatal("unstable result or leaked paths")
	}
	x.Trace = []sim.Request{{Prompt: 8192, Output: 1}}
	a, err = s.Simulate(s.Initial, x)
	if err != nil || a.Passed || a.Replay.TooLarge != 1 {
		t.Fatal("context failure")
	}
	x.Trace = nil
	rate, cap := 2.0, 1.0
	x.Prices.Rental = &rate
	x.Prices.HourLimit = &cap
	a, err = s.Simulate(s.Initial, x)
	if err != nil || a.Passed || !a.Replay.Passed {
		t.Fatal("price gate")
	}
}
