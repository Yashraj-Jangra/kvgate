package planner

import (
	"archive/zip"
	"bytes"
	"testing"
)

func TestRequestModels(t *testing.T) {
	s := example(t)
	count := len(s.Models)
	req := request{Scenario: s.Initial}
	req.Scenario.Upload = `{"model_type":"example","num_hidden_layers":2,"hidden_size":128,"num_attention_heads":4}`
	n := 1.0
	req.Scenario.Config.ParamsB = &n
	local, err := s.withModels(&req)
	if err != nil || len(s.Models) != count || len(local.Models) != count+1 {
		t.Fatal(err)
	}
	a, err := local.Analyze(req.Scenario, nil)
	if err != nil || a.Result.NumLayers != 2 {
		t.Fatal(err)
	}
	data, err := local.bundle(req.Scenario, a)
	if err != nil {
		t.Fatal(err)
	}
	z, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	if _, err = z.Open("imported.json"); err != nil {
		t.Fatal(err)
	}
	req.Scenario.Upload = "bad"
	if _, err = s.withModels(&req); err == nil {
		t.Fatal("bad upload")
	}
}
func TestInteractiveGridAndChoices(t *testing.T) {
	s := example(t)
	a, err := s.Analyze(s.Initial, nil)
	if err != nil {
		t.Fatal(err)
	}
	grid := s.Grid(s.Initial, nil)
	if len(grid) != 16 || grid[10].Peak != a.Result.PeakVRAMGiB {
		t.Fatal(grid)
	}
	opt, err := s.Choices(s.Initial, "capacity", false)
	if err != nil || len(opt.Accepted) == 0 || opt.Best.WeightDtype != "bf16" {
		t.Fatal(err)
	}
}
