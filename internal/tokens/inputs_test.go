package tokens

import (
	"github.com/Yashraj-Jangra/kvgate/internal/config"
	"os"
	"path/filepath"
	"testing"
)

func TestLocalInputs(t *testing.T) {
	dir := t.TempDir()
	put := func(name, s string) {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(s), 0600); err != nil {
			t.Fatal(err)
		}
	}
	put("a", "hello\u2003world")
	put("b", "unknown")
	put("tool", `{"name":"add"}`)
	put("tok", `{"version":"1.0","pre_tokenizer":{"type":"WhitespaceSplit"},"model":{"type":"WordLevel","vocab":{"<unk>":0,"hello":1},"unk_token":"<unk>"}}`)
	c := &config.Config{BaseDir: dir, PromptFile: "a", PromptFiles: []string{"b"}, ToolSchemas: []string{"tool"}, ChatTemplate: "user {{prompt}} tools {{tools}}", TokenizerFile: "tok"}
	est, err := FromConfig(c, "")
	if err != nil || est.Tokens != 6 || est.Estimated || est.Method != "local-wordlevel" {
		t.Fatal(est, err)
	}
	put("tok", `{"model":{"type":"BPE"}}`)
	if _, err = FromConfig(c, ""); err == nil {
		t.Fatal("unsupported tokenizer")
	}
	c.TokenizerFile = ""
	if e, err := FromConfig(c, ""); err != nil || !e.Estimated || e.Lines != 2 {
		t.Fatal(e, err)
	}
	c.ChatTemplate = "{{prompt}}"
	if _, err = FromConfig(c, ""); err == nil {
		t.Fatal("silently dropped tools")
	}
	c.ChatTemplate = ""
	put("tool", "null")
	if _, err = FromConfig(c, ""); err == nil {
		t.Fatal("invalid schema")
	}
	c.PromptTokens = new(int)
	if e, err := FromConfig(c, ""); err != nil || e.Tokens != 0 || e.Estimated {
		t.Fatal(e, err)
	}
}
