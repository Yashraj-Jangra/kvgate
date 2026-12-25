// Package catalog builds a read-only snapshot from the same fixtures as the planners.
package catalog

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"github.com/Yashraj-Jangra/kvgate/internal/budget"
	"github.com/Yashraj-Jangra/kvgate/internal/planner"
	"github.com/Yashraj-Jangra/kvgate/testdata"
	"net/url"
	"strings"
	"time"
)

const Revision = "2026-12-25.1"
const verified = "2026-12-25"

type Record struct {
	ID       string  `json:"id"`
	Kind     string  `json:"kind"`
	Label    string  `json:"label"`
	Source   string  `json:"source"`
	Revision string  `json:"revision"`
	Verified string  `json:"verified"`
	GiB      float64 `json:"nominal_gib,omitempty"`
	Notes    string  `json:"notes,omitempty"`
	License  string  `json:"license,omitempty"`
	Fixture  string  `json:"fixture,omitempty"`
	Task     string  `json:"task,omitempty"`
}
type Snapshot struct {
	Schema   int      `json:"schema"`
	Revision string   `json:"revision"`
	Records  []Record `json:"records"`
}

var cards = map[string]struct{ repo, license, task string }{
	"llama3-8b":            {"meta-llama/Meta-Llama-3-8B", "llama3", "generation"},
	"llama2-7b-mha":        {"meta-llama/Llama-2-7b-hf", "llama2", "generation"},
	"qwen2.5-7b":           {"Qwen/Qwen2.5-7B-Instruct", "apache-2.0", "generation"},
	"falcon-7b-mqa":        {"tiiuae/falcon-7b", "apache-2.0", "generation"},
	"deepseek-v3-mla":      {"deepseek-ai/DeepSeek-V3", "DeepSeek Model License", "generation"},
	"qwen3-8b":             {"Qwen/Qwen3-8B", "apache-2.0", "generation"},
	"qwen3-30b-a3b":        {"Qwen/Qwen3-30B-A3B", "apache-2.0", "generation"},
	"mixtral-8x7b":         {"mistralai/Mixtral-8x7B-v0.1", "apache-2.0", "generation"},
	"mistral-7b-v0.1":      {"mistralai/Mistral-7B-v0.1", "apache-2.0", "generation"},
	"phi3-mini-4k":         {"microsoft/Phi-3-mini-4k-instruct", "mit", "generation"},
	"gpt2":                 {"openai-community/gpt2", "mit", "generation"},
	"gemma3-4b":            {"google/gemma-3-4b-it", "gemma", "generation"},
	"gpt-oss-20b":          {"openai/gpt-oss-20b", "apache-2.0", "generation"},
	"glm4-9b":              {"zai-org/glm-4-9b-chat-hf", "glm-4", "chat"},
	"minimax-m2":           {"MiniMaxAI/MiniMax-M2", "modified-mit", "generation"},
	"kimi-k2":              {"moonshotai/Kimi-K2-Instruct", "modified-mit", "generation"},
	"qwen3-embedding-0.6b": {"Qwen/Qwen3-Embedding-0.6B", "apache-2.0", "embedding"},
	"qwen3-reranker-0.6b":  {"Qwen/Qwen3-Reranker-0.6B", "apache-2.0", "reranking"},
}

func source(id string) string {
	switch {
	case strings.HasPrefix(id, "apple-"):
		return "https://support.apple.com/en-us/121555"
	case strings.HasPrefix(id, "aws-"):
		return "https://aws.amazon.com/ec2/instance-types/g5/"
	case strings.HasPrefix(id, "mi"):
		return "https://rocm.docs.amd.com/projects/ai-ecosystem/en/latest/optimization/workload-optimization.html"
	case strings.HasPrefix(id, "gaudi"):
		return "https://cdrdv2-public.intel.com/817488/Gaudi%203%20PCIe%20Product%20Brief_RB_1_V6.pdf"
	case strings.HasPrefix(id, "rtxpro"):
		return "https://www.nvidia.com/en-us/data-center/rtx-pro-6000-blackwell-server-edition/"
	case strings.HasPrefix(id, "rtx"):
		return "https://www.nvidia.com/en-us/geforce/graphics-cards/compare/"
	}
	sku, _, _ := strings.Cut(id, "-")
	if sku == "t4" {
		sku = "tesla-t4"
	}
	return "https://www.nvidia.com/en-us/data-center/" + sku + "/"
}

func Builtin() (Snapshot, error) {
	s := Snapshot{Schema: 1, Revision: Revision}
	session, err := planner.New("")
	if err != nil {
		return s, err
	}
	for _, p := range budget.ListPresets() {
		s.Records = append(s.Records, Record{ID: p.Name, Label: p.Label, Kind: "device", GiB: p.VRAMGiB, Notes: p.Note, Revision: Revision, Verified: verified, Source: source(p.Name)})
	}
	s.Records = append(s.Records, Record{ID: "custom", Label: "User-supplied capacity", Kind: "custom", Notes: "Set vram_gb in GiB per device", Revision: Revision, Verified: verified, Source: "https://github.com/Yashraj-Jangra/kvgate/blob/main/docs/inputs.md"})
	for _, m := range session.Models {
		id := strings.TrimSuffix(m.File, ".json")
		info, ok := cards[id]
		if !ok {
			return s, fmt.Errorf("no model card for %s", id)
		}
		data, err := fixtures.Files.ReadFile(m.File)
		if err != nil {
			return s, err
		}
		var normalized any
		if err = json.Unmarshal(data, &normalized); err != nil {
			return s, err
		}
		canonical, _ := json.Marshal(normalized)
		s.Records = append(s.Records, Record{ID: id, Kind: "model", Label: m.Name, Task: info.task, Fixture: m.File, License: info.license, Revision: fmt.Sprintf("sha256:%x", sha256.Sum256(canonical)), Verified: verified, Source: "https://huggingface.co/" + info.repo})
	}
	return s, s.Validate()
}

func (s Snapshot) Validate() error {
	if s.Schema != 1 || s.Revision == "" || len(s.Records) == 0 || len(s.Records) > 4096 {
		return fmt.Errorf("invalid catalog schema, revision or record count")
	}
	seen := map[string]bool{}
	for _, r := range s.Records {
		id := strings.ToLower(r.ID)
		_, err := time.Parse("2006-01-02", r.Verified)
		u, e := url.Parse(r.Source)
		if id == "" || seen[id] || r.Label == "" || r.Revision == "" || err != nil || e != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil {
			return fmt.Errorf("invalid or duplicate catalog record %q", id)
		}
		seen[id] = true
		switch r.Kind {
		case "device":
			if !(r.GiB > 0 && r.GiB <= 1e6) {
				return fmt.Errorf("invalid device capacity")
			}
		case "custom":
		case "model":
			if r.License == "" || r.Fixture == "" || r.Task == "" {
				return fmt.Errorf("model metadata missing")
			}
		default:
			return fmt.Errorf("invalid record kind")
		}
	}
	return nil
}

func (s Snapshot) Find(query string, exact bool) Snapshot {
	out := s
	out.Records = nil
	q := strings.ToLower(strings.TrimSpace(query))
	for _, r := range s.Records {
		if strings.EqualFold(r.ID, q) || !exact && strings.Contains(strings.ToLower(strings.Join([]string{r.ID, r.Label, r.Task, r.Kind, r.License, r.Notes}, " ")), q) {
			out.Records = append(out.Records, r)
		}
	}
	return out
}
