// Package observe handles redacted measurements. Static budget execution
// has no dependency on an observation source or stored profile.
package observe

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"regexp"
	"time"
)

type Scope struct {
	Model    string `json:"model"`
	Revision string `json:"revision"`
	Engine   string `json:"engine"`
	Hardware string `json:"hardware"`
	Workload string `json:"workload"`
}

type Sample struct {
	Started     *float64  `json:"started_unix_seconds,omitempty"`
	At          time.Time `json:"at"`
	Reset       bool      `json:"reset,omitempty"`
	Memory      *float64  `json:"memory_gib,omitempty"`
	Cache       *float64  `json:"cache_pct,omitempty"`
	Waiting     *float64  `json:"waiting,omitempty"`
	Running     *float64  `json:"running,omitempty"`
	Preemptions *float64  `json:"preemptions_total,omitempty"`
	Tokens      *float64  `json:"output_tokens_total,omitempty"`
	Rate        *float64  `json:"output_tokens_per_second,omitempty"`
	TTFT        *float64  `json:"ttft_seconds,omitempty"`
	Sum         *float64  `json:"ttft_seconds_sum,omitempty"`
	Count       *float64  `json:"ttft_seconds_count,omitempty"`
	Predicted   *float64  `json:"predicted_gib,omitempty"`
}
type Recording struct {
	Scope   Scope    `json:"scope"`
	Samples []Sample `json:"samples"`
}
type Interval struct {
	Reset       bool     `json:"reset"`
	Rate        *float64 `json:"output_tokens_per_second"`
	TTFT        *float64 `json:"ttft_seconds"`
	Preemptions *float64 `json:"preemptions"`
}

const MaxBytes = 1 << 20

// Decode only accepts a single bounded document. Errors deliberately avoid
// echoing unknown field names and input values from monitoring systems.
func Decode(r io.Reader, dst any) error {
	b, err := io.ReadAll(io.LimitReader(r, MaxBytes+1))
	if err != nil {
		return fmt.Errorf("cannot read observations")
	}
	if len(b) > MaxBytes {
		return fmt.Errorf("observation document exceeds 1 MiB")
	}
	d := json.NewDecoder(bytes.NewReader(b))
	d.DisallowUnknownFields()
	if d.Decode(dst) != nil || d.Decode(new(any)) != io.EOF {
		return fmt.Errorf("expected one redacted JSON document with known fields and RFC3339 timestamps")
	}
	return nil
}

var identifier = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_.:+-]{0,95}$`)

func (s Scope) Validate(required bool) error {
	for _, id := range []string{s.Model, s.Revision, s.Engine, s.Hardware, s.Workload} {
		if id == "" && !required {
			continue
		}
		if !identifier.MatchString(id) {
			return fmt.Errorf("use short redacted identifiers for model, revision, engine, hardware and workload")
		}
	}
	return nil
}

func (r Recording) Validate() error {
	if err := r.Scope.Validate(false); err != nil {
		return err
	}
	if len(r.Samples) == 0 || len(r.Samples) > 1024 {
		return fmt.Errorf("expected 1–1024 ordered samples")
	}
	for i, s := range r.Samples {
		if s.At.IsZero() || s.At.Year() < 1970 || s.At.Year() > 9998 || i > 0 && !s.At.After(r.Samples[i-1].At) {
			return fmt.Errorf("sample %d requires a strictly increasing timestamp", i+1)
		}
		present := false
		for _, v := range []*float64{s.Memory, s.Cache, s.Waiting, s.Running, s.Preemptions, s.Tokens, s.Rate, s.TTFT, s.Sum, s.Count} {
			if v == nil {
				continue
			}
			present = true
			if !(*v >= 0 && *v <= 1<<53) {
				return fmt.Errorf("invalid measurement at sample %d", i+1)
			}
		}
		for _, v := range []*float64{s.Waiting, s.Running, s.Count, s.Preemptions, s.Tokens} {
			if v != nil && math.Trunc(*v) != *v {
				return fmt.Errorf("expected integer count at sample %d", i+1)
			}
		}
		if s.Started != nil && !(*s.Started >= 0 && *s.Started <= 1e12) {
			return fmt.Errorf("invalid process start at sample %d", i+1)
		}
		if !present || s.Cache != nil && *s.Cache > 100 || (s.Count == nil) != (s.Sum == nil) || s.Predicted != nil && !(*s.Predicted > 0 && *s.Predicted <= 1e12) {
			return fmt.Errorf("check measurements, cache percent, predicted GiB and paired TTFT counters at sample %d", i+1)
		}
	}
	return nil
}

func number(n float64) *float64    { return &n }
func decreased(a, b *float64) bool { return a != nil && b != nil && *b < *a }

// Intervals uses adjacent samples only. Any counter reset invalidates every
// delta spanning that boundary. Direct gauges remain valid at a restart.
func (r Recording) Intervals() []Interval {
	rows := make([]Interval, len(r.Samples))
	for i, s := range r.Samples {
		row := &rows[i]
		row.Rate, row.TTFT, row.Reset = s.Rate, s.TTFT, s.Reset
		if i == 0 {
			continue
		}
		prev := r.Samples[i-1]
		restarted := prev.Started != nil && s.Started != nil && *prev.Started != *s.Started
		row.Reset = row.Reset || restarted || decreased(prev.Tokens, s.Tokens) || decreased(prev.Preemptions, s.Preemptions) || decreased(prev.Sum, s.Sum) || decreased(prev.Count, s.Count)
		if row.Reset {
			continue
		}
		if row.Rate == nil && s.Tokens != nil && prev.Tokens != nil {
			row.Rate = number((*s.Tokens - *prev.Tokens) / s.At.Sub(prev.At).Seconds())
		}
		if s.Preemptions != nil && prev.Preemptions != nil {
			row.Preemptions = number(*s.Preemptions - *prev.Preemptions)
		}
		if row.TTFT == nil && s.Count != nil && prev.Count != nil && *s.Count > *prev.Count {
			row.TTFT = number((*s.Sum - *prev.Sum) / (*s.Count - *prev.Count))
		}
	}
	return rows
}
