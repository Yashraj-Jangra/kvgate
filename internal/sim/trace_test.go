package sim

import (
	"reflect"
	"strings"
	"testing"
)

func TestSeedAndTurns(t *testing.T) {
	p, g := Defaults()
	a, err := g.Generate()
	if err != nil || p.Validate() != nil {
		t.Fatal(err)
	}
	b, _ := g.Generate()
	if !reflect.DeepEqual(a, b) || a[1].Prompt < a[0].Prompt+a[0].Output+g.PromptMin || a[g.Spike].Arrival != 1 || a[0].Session != a[1].Session {
		t.Fatal(a)
	}
	g.Seed++
	b, _ = g.Generate()
	if reflect.DeepEqual(a, b) {
		t.Fatal("seed ignored")
	}
	g.Prefix = g.PromptMin + 1
	if _, err := g.Generate(); err == nil {
		t.Fatal("oversized prefix")
	}
}
func TestTraceBounds(t *testing.T) {
	for _, s := range []string{`null`, `[]`, `[{"prompt":1,"output":1,"text":"private"}]`, `[{"prompt":2,"output":1,"prefix":1}]`, `[{"prompt":1,"output":2}]{}`, `[{"arrival":1,"prompt":1,"output":2},{"prompt":1,"output":1}]`, strings.Repeat(" ", 1<<18)} {
		var q []Request
		if StrictJSON(strings.NewReader(s), &q) == nil && Validate(q) == nil {
			t.Fatal("accepted invalid trace")
		}
	}
}
