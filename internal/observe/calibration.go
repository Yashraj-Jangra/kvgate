package observe

import (
	"fmt"
	"math"
	"time"
)

type Stats struct {
	Total    int     `json:"samples"`
	Used     int     `json:"paired"`
	Coverage float64 `json:"coverage_pct"`
	Bias     float64 `json:"mean_residual_gib"`
	MAE      float64 `json:"mae_gib"`
	RMSE     float64 `json:"rmse_gib"`
	Max      float64 `json:"max_absolute_gib"`
}
type Pair struct {
	At        time.Time `json:"at"`
	Predicted float64   `json:"predicted_gib"`
	Observed  float64   `json:"memory_gib"`
	Residual  float64   `json:"residual_gib"`
	Adjusted  float64   `json:"adjusted_gib"`
	Error     float64   `json:"adjusted_residual_gib"`
}
type Profile struct {
	Schema   int       `json:"schema"`
	Scope    Scope     `json:"scope"`
	Last     time.Time `json:"last_observation"`
	Training Stats     `json:"training"`
}
type Report struct {
	Profile  Profile   `json:"profile"`
	Scope    Scope     `json:"scope"`
	Mode     string    `json:"mode"`
	AsOf     time.Time `json:"as_of"`
	AgeDays  float64   `json:"age_days"`
	Stale    bool      `json:"stale"`
	Raw      Stats     `json:"raw"`
	Adjusted Stats     `json:"adjusted"`
	Pairs    []Pair    `json:"pairs"`
	Warnings []string  `json:"warnings"`
}

func (s *Stats) add(v float64) {
	s.Used++
	s.Bias += v
	s.MAE += math.Abs(v)
	s.RMSE += v * v
	s.Max = max(s.Max, math.Abs(v))
}
func (s *Stats) finish() {
	n := float64(s.Used)
	s.Coverage = 100 * n / float64(s.Total)
	s.Bias /= n
	s.MAE /= n
	s.RMSE = math.Sqrt(s.RMSE / n)
}

func (p Profile) Validate() error {
	if err := p.Scope.Validate(true); err != nil {
		return err
	}
	t := p.Training
	if p.Schema != 1 || p.Last.IsZero() || p.Last.Year() < 1970 || p.Last.Year() > 9998 || t.Used < 1 || t.Total < t.Used || t.Total > 1024 ||
		math.Abs(t.Coverage-100*float64(t.Used)/float64(t.Total)) > 1e-8 ||
		!(math.Abs(t.Bias) <= t.MAE+1e-7 && t.MAE <= t.RMSE+1e-7 && t.RMSE <= t.Max+1e-7 && t.Max <= 1e12) {
		return fmt.Errorf("invalid calibration profile schema, date or training statistics")
	}
	return nil
}

// Compare fits only on the supplied training recording. When a profile is
// supplied the offset is frozen, including for a different held-out workload.
func Compare(r Recording, baseline float64, frozen *Profile, asOf time.Time) (Report, error) {
	var out Report
	if err := r.Validate(); err != nil {
		return out, err
	}
	if err := r.Scope.Validate(true); err != nil {
		return out, err
	}
	if !(baseline >= 0 && baseline <= 1e12) {
		return out, fmt.Errorf("invalid baseline memory")
	}
	out.Scope, out.AsOf = r.Scope, asOf.UTC()
	out.Raw.Total = len(r.Samples)
	out.Adjusted.Total = len(r.Samples)
	var last time.Time
	for _, s := range r.Samples {
		if s.Memory == nil {
			continue
		}
		predicted := baseline
		if s.Predicted != nil {
			predicted = *s.Predicted
		}
		if predicted == 0 {
			continue
		}
		if *s.Memory > 1e12 {
			return out, fmt.Errorf("memory exceeds supported range")
		}
		delta := *s.Memory - predicted
		out.Raw.add(delta)
		out.Pairs = append(out.Pairs, Pair{At: s.At, Predicted: predicted, Observed: *s.Memory, Residual: delta})
		last = s.At
	}
	if out.Raw.Used == 0 {
		return out, fmt.Errorf("no paired memory samples, supply memory_gib and predicted_gib or a model config")
	}
	out.Raw.finish()
	out.Mode = "training"
	out.Profile = Profile{1, r.Scope, last, out.Raw}
	if frozen != nil {
		if err := frozen.Validate(); err != nil {
			return out, err
		}
		scope := frozen.Scope
		scope.Workload = r.Scope.Workload
		if scope != r.Scope {
			return out, fmt.Errorf("profile model, revision, engine or hardware mismatch")
		}
		out.Profile = *frozen
		out.Mode = "same workload"
		if frozen.Scope.Workload != r.Scope.Workload {
			out.Mode = "held-out workload"
		}
	}
	for i := range out.Pairs {
		pair := &out.Pairs[i]
		pair.Adjusted = max(0, pair.Predicted+out.Profile.Training.Bias)
		pair.Error = pair.Observed - pair.Adjusted
		out.Adjusted.add(pair.Error)
	}
	out.Adjusted.finish()
	out.AgeDays = asOf.Sub(out.Profile.Last).Hours() / 24
	out.Stale = out.AgeDays > 30
	warn := func(s string) { out.Warnings = append(out.Warnings, s) }
	if out.Stale {
		warn("Stale profile. Last training observation is over 30 days old.")
	}
	if out.AgeDays < 0 || last.After(asOf) {
		warn("Observation time is in the future. Check clocks and as-of time.")
	}
	if out.Profile.Training.Used < 3 {
		warn("Fewer than three training pairs. Collect more observations.")
	}
	if out.Mode != "held-out workload" {
		warn("Error is not independent validation. Evaluate a distinct held-out workload.")
	}
	if out.Adjusted.MAE > out.Raw.MAE {
		warn("Adjustment increased mean absolute error. Keep the original estimate.")
	}
	if out.Raw.Used < out.Raw.Total {
		warn("Unpaired samples were excluded from error metrics.")
	}
	warn("Advisory comparison only. Static gates and model configuration are unchanged.")
	return out, nil
}
