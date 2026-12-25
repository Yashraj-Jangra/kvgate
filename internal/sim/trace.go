// Package sim implements bounded, offline scheduling experiments. A step is
// an ordinal scheduling round, never a measurement of elapsed time.
package sim

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"math/rand/v2"
)

// Prompt is the full input for this turn including any prior messages.
// Positive session IDs serialize turns. Matching prefix IDs attest to
// identical token content, without ever collecting that content.
type Request struct {
	Arrival  int `json:"arrival"`
	Prompt   int `json:"prompt"`
	Output   int `json:"output"`
	Session  int `json:"session,omitempty"`
	PrefixID int `json:"prefix_id,omitempty"`
	Prefix   int `json:"prefix,omitempty"`
}

type Profile struct {
	Steps       int     `json:"steps"`
	Batch       int     `json:"batch"`
	Queue       int     `json:"queue"`
	Decode      int     `json:"decode"`
	FragmentPct float64 `json:"fragment_pct"`
	Share       bool    `json:"share"`
	Retain      int     `json:"retain"`
	Preempt     bool    `json:"preempt"`
}
type Generator struct {
	Seed      uint32 `json:"seed"`
	Count     int    `json:"count"`
	PromptMin int    `json:"prompt_min"`
	PromptMax int    `json:"prompt_max"`
	OutputMin int    `json:"output_min"`
	OutputMax int    `json:"output_max"`
	Turns     int    `json:"turns"`
	Spike     int    `json:"spike"`
	Prefix    int    `json:"prefix"`
}

func Defaults() (Profile, Generator) {
	return Profile{Steps: 96, Batch: 16, Queue: 64, Decode: 32, Share: true, Retain: 4, Preempt: true},
		Generator{Seed: 42, Count: 60, PromptMin: 256, PromptMax: 2048, OutputMin: 32, OutputMax: 384, Turns: 2, Spike: 6, Prefix: 128}
}

func (p Profile) Validate() error {
	if p.Steps < 1 || p.Steps > 2048 || p.Batch < 1 || p.Batch > 512 || p.Queue < 0 || p.Queue > 512 || p.Decode < 1 || p.Decode > 1000000 || !(p.FragmentPct >= 0 && p.FragmentPct <= 95) || p.Retain < 0 || p.Retain > 2048 {
		return fmt.Errorf("expected steps 1–2048, batch 1–512, queue 0–512, decode 1–1000000, fragmentation 0–95%% and retention 0–2048 steps")
	}
	return nil
}

func (g Generator) Generate() ([]Request, error) {
	if g.Count < 1 || g.Count > 512 || g.Turns < 1 || g.Turns > 32 || g.Spike < 1 || g.Spike > 512 || g.PromptMin < 1 || g.PromptMax < g.PromptMin || g.PromptMax > 1000000 || g.OutputMin < 1 || g.OutputMax < g.OutputMin || g.OutputMax > 1000000 || g.Prefix < 0 || g.Prefix > g.PromptMin {
		return nil, fmt.Errorf("expected 1–512 requests, 1–32 turns, spike 1–512, ordered token ranges 1–1000000 and prefix no longer than minimum prompt")
	}
	rng := rand.New(rand.NewPCG(uint64(g.Seed), 1))
	pick := func(lo, hi int) int { return lo + int(rng.Uint64N(uint64(hi-lo+1))) }
	out := make([]Request, g.Count)
	history := 0
	for i := range out {
		if i%g.Turns == 0 {
			history = 0
		}
		q := Request{Arrival: i / g.Spike, Session: i/g.Turns + 1, Prompt: history + pick(g.PromptMin, g.PromptMax), Output: pick(g.OutputMin, g.OutputMax), Prefix: g.Prefix}
		if q.Prefix > 0 {
			q.PrefixID = 1
		}
		history = q.Prompt + q.Output
		out[i] = q
	}
	return out, Validate(out)
}

func Validate(trace []Request) error {
	if len(trace) < 1 || len(trace) > 512 {
		return fmt.Errorf("trace needs 1–512 requests")
	}
	ids := map[int]int{}
	for i, q := range trace {
		if q.Arrival < 0 || q.Arrival > 2047 || (i > 0 && trace[i-1].Arrival > q.Arrival) || q.Session < 0 || q.Prompt < 1 || q.Prompt > 64000000 || q.Output < 1 || q.Output > 1000000 || q.PrefixID < 0 || q.Prefix < 0 || q.Prefix > q.Prompt || (q.PrefixID == 0) != (q.Prefix == 0) {
			return fmt.Errorf("invalid request %d, use ordered arrivals, positive token counts and nonnegative IDs with matching prefixes", i+1)
		}
		if n, ok := ids[q.PrefixID]; ok && n != q.Prefix {
			return fmt.Errorf("prefix length mismatch at request %d", i+1)
		}
		ids[q.PrefixID] = q.Prefix
	}
	return nil
}

// StrictJSON rejects unknown fields, trailing documents and oversized inputs.
func StrictJSON(r io.Reader, v any) error {
	const limit = 128 << 10
	b, err := io.ReadAll(io.LimitReader(r, limit+1))
	if err != nil {
		return err
	}
	if len(b) > limit || bytes.Equal(bytes.TrimSpace(b), []byte("null")) {
		return fmt.Errorf("expected non-null JSON up to 128 KiB")
	}
	d := json.NewDecoder(bytes.NewReader(b))
	d.DisallowUnknownFields()
	if err := d.Decode(v); err != nil {
		return err
	}
	if d.Decode(new(any)) != io.EOF {
		return fmt.Errorf("expected one JSON document")
	}
	return nil
}
