package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/Yashraj-Jangra/kvgate/internal/config"
	"github.com/Yashraj-Jangra/kvgate/internal/model"
	"github.com/Yashraj-Jangra/kvgate/internal/optimize"
	"github.com/Yashraj-Jangra/kvgate/internal/tokens"
	"gopkg.in/yaml.v3"
)

func runOptimize(args []string, out, stderr io.Writer) int {
	fs := flag.NewFlagSet("optimize", flag.ContinueOnError)
	fs.SetOutput(stderr)
	path := fs.String("config", "kvgate.yaml", "workload YAML")
	format := fs.String("format", "table", "table or json")
	export := fs.String("export", "", "create new YAML file for best passing candidate")
	limit := fs.Int("limit", 10, "table rows per section (0 shows all)")
	space := optimize.Space{Prices: map[string]float64{}}
	fs.StringVar(&space.Rank, "rank", "headroom", "headroom, cost, precision or capacity")
	fs.StringVar(&space.MinWeight, "min-weight", "", "minimum weight precision (defaults to input)")
	fs.StringVar(&space.MinKV, "min-kv", "", "minimum KV precision (defaults to input)")
	fs.IntVar(&space.MinContext, "min-context", 0, "minimum context (defaults to input)")
	fs.IntVar(&space.MinConcurrency, "min-concurrency", 0, "minimum requests (defaults to input)")
	list := func(key, help string, add func(string) error) {
		fs.Func(key, help+" (comma separated)", func(raw string) error {
			for _, v := range strings.Split(raw, ",") {
				v = strings.TrimSpace(strings.ToLower(v))
				if v == "" {
					return fmt.Errorf("empty %s choice", key)
				}
				if err := add(v); err != nil {
					return err
				}
			}
			return nil
		})
	}
	words := func(dst *[]string) func(string) error {
		return func(x string) error { *dst = append(*dst, x); return nil }
	}
	ints := func(dst *[]int) func(string) error {
		return func(x string) error {
			n, err := strconv.Atoi(x)
			if err != nil {
				return err
			}
			*dst = append(*dst, n)
			return nil
		}
	}
	list("gpus", "preset IDs or custom", words(&space.GPUs))
	list("weights", "weight dtypes", words(&space.Weights))
	list("kv", "cache dtypes", words(&space.KV))
	list("layouts", "pooled or tp", words(&space.Layouts))
	list("counts", "GPU counts", ints(&space.Counts))
	list("contexts", "context lengths", ints(&space.Contexts))
	list("concurrency", "request counts", ints(&space.Concurrency))
	list("prices", "device=hourly_rate", func(x string) error {
		id, p, _ := strings.Cut(x, "=")
		if _, ok := space.Prices[id]; ok {
			return fmt.Errorf("repeated price for %q", id)
		}
		v, err := strconv.ParseFloat(p, 64)
		if err != nil {
			return err
		}
		space.Prices[id] = v
		return nil
	})
	fail := func(err error) int { fmt.Fprintln(stderr, "kvgate optimize:", err); return exitError }
	if err := fs.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return exitPass
		}
		return exitError
	}
	if fs.NArg() != 0 || *limit < 0 || (*format != "json" && *format != "table") {
		return fail(fmt.Errorf("expected flags only, nonnegative limit and table or json format"))
	}
	c, m, p, err := loadWorkload(*path)
	if err != nil {
		return fail(err)
	}
	result, err := optimize.Run(*c, m, p, space)
	if err != nil {
		return fail(err)
	}
	if *export != "" && result.Config != nil {
		if err = exportCandidate(*result.Config, *export); err != nil {
			return fail(err)
		}
	}
	if *format == "json" {
		err = json.NewEncoder(out).Encode(result)
	} else {
		var b strings.Builder
		fmt.Fprintf(&b, "%d passed · %d rejected · rank by %s\n%s\n", len(result.Accepted), len(result.Rejected), result.Rank, result.Notes)
		render := func(label string, rows []optimize.Candidate) {
			for i, x := range rows {
				if *limit > 0 && i == *limit {
					fmt.Fprintf(&b, "… %d more %s (use --limit 0)\n", len(rows)-i, label)
					break
				}
				fmt.Fprintf(&b, "%s %dx %-20s %s  %d ctx × %d requests  %s weights / %s KV", label, x.Count, x.GPU, x.Layout, x.Context, x.Concurrency, x.Weight, x.KV)
				if x.Cost != nil {
					fmt.Fprintf(&b, "  %g/hour", *x.Cost)
				}
				if x.Reason != "" {
					fmt.Fprintf(&b, "  %s\n", x.Reason)
				} else {
					fmt.Fprintf(&b, "  %.3f GiB peak  %+.3f GiB/device margin  %d max\n", x.Peak, x.Headroom, x.Capacity)
				}
			}
		}
		render("PASS", result.Accepted)
		render("REJECT", result.Rejected)
		if result.Best != nil {
			for _, note := range result.Best.Assumptions {
				fmt.Fprintln(&b, "  -", note)
			}
		}
		_, err = io.WriteString(out, b.String())
	}
	if err != nil {
		return fail(err)
	}
	if result.Best == nil {
		return exitFail
	}
	return exitPass
}

func loadWorkload(path string) (*config.Config, *model.Spec, tokens.Estimate, error) {
	c, err := config.LoadFile(path)
	if err != nil {
		return nil, nil, tokens.Estimate{}, err
	}
	if c.ModelConfig == "" {
		return nil, nil, tokens.Estimate{}, fmt.Errorf("model_config is required")
	}
	m, err := model.LoadInputs(c.ResolvedModelPath(), c.ResolvedCheckpoint(), c.ModelRevision)
	if err != nil {
		return nil, nil, tokens.Estimate{}, err
	}
	p, err := tokens.FromConfig(c, "")
	return c, m, p, err
}

func exportCandidate(c config.Config, path string) error {
	dir, err := filepath.Abs(filepath.Dir(path))
	if err != nil {
		return err
	}
	rebase := func(p string) string {
		if p == "" || filepath.IsAbs(p) {
			return p
		}
		abs := filepath.Join(c.BaseDir, p)
		rel, err := filepath.Rel(dir, abs)
		if err != nil {
			return abs
		}
		return filepath.ToSlash(rel)
	}
	c.ModelConfig = rebase(c.ModelConfig)
	c.Checkpoint = rebase(c.Checkpoint)
	c.PromptFile = rebase(c.PromptFile)
	c.TokenizerFile = rebase(c.TokenizerFile)
	for i, p := range c.PromptFiles {
		c.PromptFiles[i] = rebase(p)
	}
	for i, p := range c.ToolSchemas {
		c.ToolSchemas[i] = rebase(p)
	}
	data, err := yaml.Marshal(c)
	if err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	_, err = f.Write(data)
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		os.Remove(path)
	}
	return err
}
