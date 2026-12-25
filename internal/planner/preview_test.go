package planner

import (
	"bytes"
	"strings"
	"testing"
)

func TestPreview(t *testing.T) {
	s := example(t)
	u, err := newScreen(s)
	if err != nil {
		t.Fatal(err)
	}
	u.key("6")
	var b bytes.Buffer
	_, err = s.Terminal(strings.NewReader("simulate\nq\n"), &b, false)
	if err != nil {
		t.Fatal(err)
	}
	for _, v := range []string{u.frame(100, 30, false), b.String()} {
		if !strings.Contains(v, "SIMULATED PASS  21.721 GiB") || !strings.Contains(v, "Max blocked 32") {
			t.Fatal(v)
		}
	}
}
