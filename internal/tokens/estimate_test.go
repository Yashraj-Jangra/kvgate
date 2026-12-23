package tokens

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestEstimateString(t *testing.T) {
	empty := EstimateString("")
	if empty.Tokens != 0 || !empty.Estimated {
		t.Fatalf("empty estimate = %+v, want Tokens=0 Estimated=true", empty)
	}

	prose := EstimateString("You are a helpful assistant that answers questions concisely.")
	if prose.Tokens < 10 || prose.Tokens > 25 {
		t.Errorf("prose tokens = %d, expected reasonable estimate in [10, 25]", prose.Tokens)
	}
	if !strings.Contains(prose.Label, "estimated") {
		t.Errorf("label should explicitly state estimated, got %q", prose.Label)
	}

	toolJSON := EstimateString(`{"name":"get_weather","parameters":{"city":"string","unit":"celsius"}}`)
	if toolJSON.Tokens < 15 || toolJSON.Tokens > 35 {
		t.Errorf("toolJSON tokens = %d, expected reasonable estimate in [15, 35]", toolJSON.Tokens)
	}

	// Non-ASCII UTF-8 bytes should cost more than the same rune count of ASCII.
	ascii := EstimateString("hello")
	cjk := EstimateString("你好世界啊")
	if cjk.Tokens <= ascii.Tokens {
		t.Errorf("expected non-ASCII (%d) > ASCII (%d) for 5 runes", cjk.Tokens, ascii.Tokens)
	}
}

func TestFromExact(t *testing.T) {
	est, err := FromExact(512)
	if err != nil {
		t.Fatalf("FromExact(512) error: %v", err)
	}
	if est.Tokens != 512 || est.Estimated || est.Method != MethodExactOverride {
		t.Errorf("unexpected exact estimate: %+v", est)
	}
	if _, err := FromExact(-1); err == nil {
		t.Fatalf("expected error for negative exact token count")
	}
}

func TestEstimateFile(t *testing.T) {
	base, err := EstimateFile(filepath.Join("..", "..", "testdata", "system-prompt-base.txt"))
	if err != nil {
		t.Fatalf("EstimateFile base: %v", err)
	}
	head, err := EstimateFile(filepath.Join("..", "..", "testdata", "system-prompt-head.txt"))
	if err != nil {
		t.Fatalf("EstimateFile head: %v", err)
	}
	if head.Tokens <= base.Tokens {
		t.Errorf("expected head prompt (%d) > base prompt (%d)", head.Tokens, base.Tokens)
	}
}
