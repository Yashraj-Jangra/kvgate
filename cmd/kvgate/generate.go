package main

import (
	"flag"
	"fmt"
	"github.com/Yashraj-Jangra/kvgate/internal/budget"
	"github.com/Yashraj-Jangra/kvgate/internal/deployment"
	"io"
	"os"
)

func runGenerate(args []string, out, stderr io.Writer) int {
	fs := flag.NewFlagSet("generate", flag.ContinueOnError)
	fs.SetOutput(stderr)
	path := fs.String("config", "kvgate.yaml", "input plan")
	target := fs.String("target", "", "vllm, ollama or compose")
	id := fs.String("model", "", "model ID for the serving runtime")
	verify := fs.String("validate", "", "compare a previously generated file with this plan")
	fail := func(err error) int { fmt.Fprintln(stderr, "kvgate generate:", err); return exitError }
	if err := fs.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return exitPass
		}
		return exitError
	}
	if fs.NArg() != 0 {
		return fail(fmt.Errorf("unexpected arguments"))
	}
	name, err := deployment.Engine(*target)
	if err != nil {
		return fail(err)
	}
	c, m, p, err := loadWorkload(*path)
	if err != nil {
		return fail(err)
	}
	if c.Engine.ID != "" && c.Engine.ID != name {
		return fail(fmt.Errorf("configured engine %s conflicts with target", c.Engine.ID))
	}
	c.Engine.ID = name
	r, err := budget.Evaluate(c, m, p)
	if err != nil {
		return fail(err)
	}
	if !r.Passed {
		for _, f := range r.Findings {
			fmt.Fprintln(stderr, f.RuleID, f.Message)
		}
		return exitFail
	}
	if m.MaxPositionEmbeddings > 0 && r.MaxModelLen > m.MaxPositionEmbeddings {
		return fail(fmt.Errorf("context exceeds declared model limit"))
	}
	data, err := deployment.Render(*c, r, *target, *id)
	if err != nil {
		return fail(err)
	}
	if *verify != "" {
		f, err := os.Open(*verify)
		if err != nil {
			return fail(err)
		}
		defer f.Close()
		actual, err := io.ReadAll(io.LimitReader(f, 1<<20))
		if err != nil {
			return fail(err)
		}
		if err = deployment.Validate(actual, data); err != nil {
			return fail(err)
		}
		fmt.Fprintln(stderr, "Validated static mapping. Runtime support remains unverified.")
		return exitPass
	}
	if _, err = out.Write(data); err != nil {
		return fail(err)
	}
	return exitPass
}
