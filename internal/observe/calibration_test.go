package observe

import (
	"math"
	"os"
	"testing"
	"time"
)

func fixture(t *testing.T, name string) Recording {
	t.Helper()
	f, err := os.Open("../../examples/" + name + ".json")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	var r Recording
	if err := Decode(f, &r); err != nil {
		t.Fatal(err)
	}
	return r
}
func TestFrozen(t *testing.T) {
	train := fixture(t, "staging")
	now := stamp(6).Add(30 * 24 * time.Hour)
	a, err := Compare(train, 0, nil, now)
	if err != nil || a.Raw.Used != 3 || a.Raw.Coverage != 75 || a.Raw.Bias != 2 || a.Adjusted.MAE != 2.0/3 || a.Stale || a.AgeDays != 30 {
		t.Fatal(a, err)
	}
	h := fixture(t, "holdout")
	b, err := Compare(h, 0, &a.Profile, now.Add(time.Second))
	if err != nil || !b.Stale || b.Profile != a.Profile || b.Mode != "held-out workload" || b.Raw.MAE != 2 || b.Adjusted.MAE != .5 || b.Adjusted.RMSE != .5 {
		t.Fatal(b, err)
	}
	h.Scope.Revision = "different"
	if _, err := Compare(h, 0, &a.Profile, now); err == nil {
		t.Fatal("revision drift")
	}
	a.Profile.Training.Bias = math.NaN()
	if a.Profile.Validate() == nil {
		t.Fatal("invalid profile")
	}
}
func TestPairs(t *testing.T) {
	r := fixture(t, "holdout")
	for i := range r.Samples {
		r.Samples[i].Predicted = nil
	}
	if _, err := Compare(r, 0, nil, stamp(0)); err == nil {
		t.Fatal("missing predictions")
	}
	a, err := Compare(r, 40, nil, stamp(0))
	if err != nil || a.Raw.Bias != 4 {
		t.Fatal(a, err)
	}
}
