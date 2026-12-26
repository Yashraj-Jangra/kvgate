//go:build teams

package team

import (
	"bytes"
	"encoding/json"
	"github.com/Yashraj-Jangra/kvgate/internal/observe"
	"github.com/Yashraj-Jangra/kvgate/internal/planner"
	"io"
)

type Policy struct {
	MaxVRAMPct, MaxVRAMDeltaPct     *float64
	MinConcurrency, MaxPromptTokens *int
}

// Only the editable numeric settings, enum choices and the stable fixture
// filename cross the storage boundary. No paths, prompts or uploaded models.
type Plan struct {
	Policy
	ModelFile, GPU, WeightDtype, KVDtype                        string
	GPUCount, Concurrency, BlockSize, OutputTokens, MaxModelLen int
	TensorParallel, FullKVCache                                 bool
	VRAMGB, ParamsB, OverheadGB, OverheadPct                    *float64
	PromptTokens                                                *int
}

func decode(r io.Reader, out any) bool {
	d := json.NewDecoder(r)
	d.DisallowUnknownFields()
	return d.Decode(out) == nil && d.Decode(new(any)) == io.EOF
}

func (c *Change) validate(s *planner.Session) error {
	var data any
	in := s.Initial
	switch c.Kind {
	case "profile":
		var p observe.Profile
		if !decode(bytes.NewReader(c.Data), &p) || p.Validate() != nil {
			return invalid
		}
		data = p
	case "policy":
		var p Policy
		if !decode(bytes.NewReader(c.Data), &p) || p == (Policy{}) {
			return invalid
		}
		data = p
	case "plan":
		var p Plan
		if !decode(bytes.NewReader(c.Data), &p) || p.OverheadGB == nil || p.OverheadPct == nil || len(p.GPU) > 64 || len(p.WeightDtype) > 12 || len(p.KVDtype) > 12 {
			return invalid
		}
		if p.VRAMGB != nil && p.GPU != "" && p.GPU != "custom" {
			return invalid
		}
		in.Model = -1
		for i, m := range s.Models {
			if p.ModelFile == m.File {
				in.Model = i
				break
			}
		}
		if in.Model < 0 {
			return invalid
		}
		data = p
	default:
		return invalid
	}
	// Re-encode the typed value to discard noncanonical input, then run the
	// same config and budget validation as a fresh planner session.
	b, e := json.Marshal(data)
	if e != nil {
		return invalid
	}
	if c.Kind != "profile" {
		if json.Unmarshal(b, &in.Config) != nil || in.Config.Validate() != nil {
			return invalid
		}
		if _, e = s.Evaluate(in); e != nil {
			return invalid
		}
	}
	c.Data = b
	return nil
}
