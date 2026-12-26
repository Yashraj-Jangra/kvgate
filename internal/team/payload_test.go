//go:build teams

package team

import (
	"encoding/json"
	"github.com/Yashraj-Jangra/kvgate/internal/planner"
	"testing"
)

func TestPayload(t *testing.T) {
	s, e := planner.New("")
	if e != nil {
		t.Fatal(e)
	}
	var p Plan
	b, _ := json.Marshal(s.Initial.Config)
	if e = json.Unmarshal(b, &p); e != nil {
		t.Fatal(e)
	}
	p.ModelFile = s.Models[0].File
	b, _ = json.Marshal(p)
	c := Change{Kind: "plan", Data: b}
	if e = c.validate(s); e != nil {
		t.Fatal(e, string(b))
	}
	for _, raw := range []string{`{"PromptFile":"private"}`, `{}`, `{"MaxVRAMPct":101}`, `null`, `{"MinConcurrency":-1}`} {
		c = Change{Kind: "policy", Data: json.RawMessage(raw)}
		if c.validate(s) == nil {
			t.Fatal("accepted", raw)
		}
	}
	c = Change{Kind: "policy", Data: json.RawMessage(`{"MaxVRAMPct":80}`)}
	if e = c.validate(s); e != nil {
		t.Fatal(e)
	}
}
