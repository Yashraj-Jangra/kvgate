package planner

import (
	"encoding/json"
	"github.com/Yashraj-Jangra/kvgate/internal/observe"
	"net/http"
	"time"
)

type comparisonInput struct {
	Recording observe.Recording `json:"recording"`
	Profile   *observe.Profile  `json:"profile,omitempty"`
	Baseline  float64           `json:"baseline_gib,omitempty"`
}

func compareRecording(w http.ResponseWriter, r *http.Request) {
	var input comparisonInput
	if err := observe.Decode(r.Body, &input); err != nil {
		http.Error(w, err.Error(), 400)
		return
	}
	report, err := observe.Compare(input.Recording, input.Baseline, input.Profile, time.Now().UTC())
	if err != nil {
		http.Error(w, err.Error(), 400)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(struct {
		Report    observe.Report     `json:"report"`
		Intervals []observe.Interval `json:"intervals"`
	}{report, input.Recording.Intervals()})
}
