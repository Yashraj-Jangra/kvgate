package tokens

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"github.com/Yashraj-Jangra/kvgate/internal/config"
)

// FromConfig resolves files once at CLI or planner startup. An explicit
// override is the entire prompt and bypasses all configured inputs.
func FromConfig(c *config.Config, override string) (Estimate, error) {
	if override != "" {
		return EstimateFile(override)
	}
	if c.PromptTokens != nil {
		return FromExact(*c.PromptTokens)
	}
	paths := c.PromptFiles
	if c.PromptFile != "" {
		paths = append([]string{c.PromptFile}, paths...)
	}
	if len(paths)+len(c.ToolSchemas) == 0 && c.ChatTemplate == "" && c.TokenizerFile == "" {
		return Estimate{}, nil
	}
	remaining := int64(32 << 20)
	read := func(path string) (string, error) {
		if strings.TrimSpace(path) == "" {
			return "", fmt.Errorf("empty input path")
		}
		name := path
		if !filepath.IsAbs(name) {
			name = filepath.Join(c.BaseDir, name)
		}
		f, err := os.Open(name)
		if err != nil {
			return "", err
		}
		defer f.Close()
		b, err := io.ReadAll(io.LimitReader(f, remaining+1))
		if err != nil {
			return "", err
		}
		remaining -= int64(len(b))
		if remaining < 0 || !utf8.Valid(b) {
			return "", fmt.Errorf("invalid UTF-8 or combined input exceeds 32 MiB at %q", path)
		}
		return string(b), nil
	}
	var prompts, tools, sources []string
	for _, path := range paths {
		s, err := read(path)
		if err != nil {
			return Estimate{}, err
		}
		prompts = append(prompts, s)
		sources = append(sources, path)
	}
	for _, path := range c.ToolSchemas {
		s, err := read(path)
		if err != nil {
			return Estimate{}, err
		}
		trimmed := strings.TrimSpace(s)
		if !json.Valid([]byte(s)) || trimmed == "" || (trimmed[0] != '{' && trimmed[0] != '[') {
			return Estimate{}, fmt.Errorf("expected a JSON object or array in tool schema %q", path)
		}
		tools = append(tools, s)
		sources = append(sources, path)
	}
	text := strings.Join(append(prompts, tools...), "\n")
	if tmpl := c.ChatTemplate; tmpl != "" {
		rest := strings.NewReplacer("{{prompt}}", "", "{{tools}}", "").Replace(tmpl)
		if strings.Count(tmpl, "{{prompt}}") != 1 || strings.Count(tmpl, "{{tools}}") > 1 || len(tools) > 0 && !strings.Contains(tmpl, "{{tools}}") || strings.Contains(rest, "{{") || strings.Contains(rest, "{%") {
			return Estimate{}, fmt.Errorf("chat_template expects one {{prompt}} and one {{tools}} when tools are configured")
		}
		text = strings.NewReplacer("{{prompt}}", strings.Join(prompts, "\n"), "{{tools}}", strings.Join(tools, "\n")).Replace(tmpl)
		sources = append(sources, "chat_template")
	}
	est := EstimateString(text)
	if c.TokenizerFile != "" {
		spec, err := read(c.TokenizerFile)
		if err != nil {
			return Estimate{}, err
		}
		count, err := wordLevel(spec, text)
		if err != nil {
			return Estimate{}, err
		}
		est.Method = "local-wordlevel"
		est.Label = "calculated with local WordLevel and WhitespaceSplit"
		est.Estimated = false
		est.Tokens = count
		sources = append(sources, c.TokenizerFile)
	}
	est.Source = strings.Join(sources, ", ")
	return est, nil
}

// Only accept pipelines whose complete count semantics are implemented.
// WordLevel produces one ID per word, including out-of-vocabulary words.
func wordLevel(spec, text string) (int, error) {
	var t struct {
		Version    string            `json:"version"`
		Truncation any               `json:"truncation"`
		Padding    any               `json:"padding"`
		Normalizer any               `json:"normalizer"`
		Added      []json.RawMessage `json:"added_tokens"`
		Post       any               `json:"post_processor"`
		Decoder    any               `json:"decoder"`
		Pre        struct {
			Type string `json:"type"`
		} `json:"pre_tokenizer"`
		Model struct {
			Type    string             `json:"type"`
			Unknown string             `json:"unk_token"`
			Vocab   map[string]*uint32 `json:"vocab"`
		} `json:"model"`
	}
	dec := json.NewDecoder(strings.NewReader(spec))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&t); err != nil {
		return 0, fmt.Errorf("tokenizer_file: %w", err)
	}
	if dec.Decode(new(any)) != io.EOF || t.Version != "" && t.Version != "1.0" || t.Normalizer != nil || t.Post != nil || t.Truncation != nil || t.Padding != nil || len(t.Added) > 0 || t.Pre.Type != "WhitespaceSplit" || t.Model.Type != "WordLevel" || t.Model.Vocab[t.Model.Unknown] == nil || t.Model.Unknown == "" {
		return 0, fmt.Errorf("unsupported tokenizer_file: expected WordLevel with unk_token and WhitespaceSplit only")
	}
	for _, v := range t.Model.Vocab {
		if v == nil {
			return 0, fmt.Errorf("invalid tokenizer vocabulary")
		}
	}
	count := 0
	for range strings.FieldsSeq(text) {
		count++
	}
	return count, nil
}
