package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

	"encoding/json"
	"github.com/Yashraj-Jangra/kvgate/internal/budget"
	"github.com/Yashraj-Jangra/kvgate/internal/config"
	"github.com/Yashraj-Jangra/kvgate/internal/engine"
	"github.com/Yashraj-Jangra/kvgate/internal/model"
	"github.com/Yashraj-Jangra/kvgate/internal/report"
	"github.com/Yashraj-Jangra/kvgate/internal/tokens"
	"github.com/Yashraj-Jangra/kvgate/internal/version"
)

const (
	exitPass  = 0
	exitFail  = 1
	exitError = 2

	cliVersion = "v" + version.Current
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		printUsage(stderr)
		return exitError
	}

	switch args[0] {
	case "gate":
		return runGate(args[1:], stdout, stderr)
	case "team":
		return runTeam(args[1:], stdout, stderr)
	case "calibrate":
		return runCalibrate(args[1:], stdout, stderr)
	case "monitor":
		return runMonitor(args[1:], stdout, stderr)
	case "simulate":
		return runSimulate(args[1:], stdout, stderr)
	case "generate":
		return runGenerate(args[1:], stdout, stderr)
	case "optimize":
		return runOptimize(args[1:], stdout, stderr)
	case "engines":
		if len(args) != 1 {
			fmt.Fprintln(stderr, "usage: kvgate engines")
			return exitError
		}
		if err := json.NewEncoder(stdout).Encode(engine.List()); err != nil {
			fmt.Fprintln(stderr, err)
			return exitError
		}
		return exitPass
	case "catalog":
		return runCatalog(args[1:], stdout, stderr)
	case "inspect":
		return runInspect(args[1:], stdout, stderr)
	case "list":
		return runList(args[1:], stdout, stderr)
	case "init":
		return runInit(args[1:], stdout, stderr)
	case "check":
		return runCheck(args[1:], stdout, stderr)
	case "diff":
		return runDiff(args[1:], stdout, stderr)
	case "web", "tui":
		return runPlanner(args[0], args[1:], os.Stdin, stdout, stderr)
	case "version", "--version", "-v":
		if len(args) != 1 {
			fmt.Fprintln(stderr, "usage: kvgate version")
			return exitError
		}
		fmt.Fprintf(stdout, "kvgate %s\n", cliVersion)
		return exitPass
	case "help", "--help", "-h":
		printUsage(stdout)
		return exitPass
	default:
		fmt.Fprintf(stderr, "kvgate: unknown command %q\n\n", args[0])
		printUsage(stderr)
		return exitError
	}
}

func printUsage(w io.Writer) {
	fmt.Fprintf(w, `kvgate %s - offline LLM VRAM and KV-cache budget gate

Usage:
  kvgate catalog search [query] | info ID | snapshot | update --url URL --sha256 HEX --output PATH
  kvgate inspect [--verify] [--format table|json] model.safetensors.index.json|model.safetensors|model.gguf
  kvgate engines
  kvgate calibrate --input JSON [--config YAML] [--profile JSON | --save PATH] [--holdout JSON]
  kvgate monitor [--input JSON | --snapshot FILE | --url URL] [--format table|json] [--output PATH]
  kvgate simulate [--config PATH] [--scenario JSON] [--trace JSON | --seed N --requests N] [--format table|json]
  kvgate optimize --config PATH [--rank headroom|cost|precision|capacity] [--export PATH]
  kvgate generate --config PATH --target vllm|ollama|compose --model ID [--validate PATH]
  kvgate list   [--format table|json]
  kvgate gate --targets JSON [--policy JSON] [--baseline JSON] [--snapshot NEW.json]
  kvgate team --help  (optional teams build or Docker)
  kvgate web    [--config kvgate.yaml | --model-config path [--params-b n]] [--port 8787]
                [--bind 127.0.0.1] [--origin https://planner.example.com]
  kvgate tui    [--fullscreen] [--config kvgate.yaml | --model-config path [--params-b n]]
  kvgate init   [--output kvgate.yaml] [--force]
  kvgate check  [--config kvgate.yaml] [--model-config path] [--prompt path] [--format table|json|markdown|sarif]
  kvgate diff   [--base-config path] [--head-config path] [--base-model path] [--head-model path]
                [--base-prompt path] [--head-prompt path] [--format table|json|markdown|sarif]
  kvgate version

Exit codes:
  0  pass (within budget and thresholds)
  1  fail (budget exceeded or regression over threshold)
  2  error (invalid flags, config, IO, or parse failure)
`, cliVersion)
}

func runInit(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("init", flag.ContinueOnError)
	fs.SetOutput(stderr)
	outPath := fs.String("output", "kvgate.yaml", "path to write starter config")
	force := fs.Bool("force", false, "overwrite existing config file")
	if err := fs.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return exitPass
		}
		return exitError
	}
	if fs.NArg() > 0 {
		fmt.Fprintf(stderr, "kvgate init: unexpected arguments: %s\n", strings.Join(fs.Args(), " "))
		return exitError
	}
	flags := os.O_WRONLY | os.O_CREATE | os.O_EXCL
	if *force {
		flags = os.O_WRONLY | os.O_CREATE | os.O_TRUNC
	}
	file, err := os.OpenFile(*outPath, flags, 0644)
	if os.IsExist(err) {
		fmt.Fprintf(stderr, "kvgate init: %q already exists (pass --force to overwrite)\n", *outPath)
		return exitError
	}
	if err == nil {
		_, err = file.WriteString(config.StarterYAML())
		if closeErr := file.Close(); err == nil {
			err = closeErr
		}
	}
	if err != nil {
		fmt.Fprintf(stderr, "kvgate init: %v\n", err)
		return exitError
	}
	fmt.Fprintf(stdout, "wrote starter config to %s\n", *outPath)
	return exitPass
}

func runCheck(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("check", flag.ContinueOnError)
	fs.SetOutput(stderr)
	cfgPath := fs.String("config", "kvgate.yaml", "path to kvgate YAML config")
	modelOverride := fs.String("model-config", "", "override Hugging Face config.json path")
	promptOverride := fs.String("prompt", "", "override prompt or tool-schema file path")
	format := fs.String("format", report.FormatTable, "output format: table, json, markdown, sarif")
	if err := fs.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return exitPass
		}
		return exitError
	}
	if fs.NArg() > 0 {
		fmt.Fprintf(stderr, "kvgate check: unexpected arguments: %s\n", strings.Join(fs.Args(), " "))
		return exitError
	}

	normFormat, err := report.ValidateFormat(*format)
	if err != nil {
		fmt.Fprintf(stderr, "kvgate check: %v\n", err)
		return exitError
	}

	cfg, err := config.LoadFile(*cfgPath)
	if err != nil {
		fmt.Fprintf(stderr, "kvgate check: %v\n", err)
		return exitError
	}

	res, err := evaluateTarget(cfg, *modelOverride, *promptOverride)
	if err != nil {
		fmt.Fprintf(stderr, "kvgate check: %v\n", err)
		return exitError
	}

	if err := report.WriteCheck(stdout, res, normFormat); err != nil {
		fmt.Fprintf(stderr, "kvgate check: %v\n", err)
		return exitError
	}
	if !res.Passed {
		return exitFail
	}
	return exitPass
}

func runDiff(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("diff", flag.ContinueOnError)
	fs.SetOutput(stderr)
	baseCfgPath := fs.String("base-config", "", "path to base kvgate YAML config")
	headCfgPath := fs.String("head-config", "", "path to head kvgate YAML config")
	baseModelOverride := fs.String("base-model", "", "override base Hugging Face config.json path")
	headModelOverride := fs.String("head-model", "", "override head Hugging Face config.json path")
	basePromptOverride := fs.String("base-prompt", "", "override base prompt or tool-schema file path")
	headPromptOverride := fs.String("head-prompt", "", "override head prompt or tool-schema file path")
	format := fs.String("format", report.FormatTable, "output format: table, json, markdown, sarif")
	if err := fs.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return exitPass
		}
		return exitError
	}
	if fs.NArg() > 0 {
		fmt.Fprintf(stderr, "kvgate diff: unexpected arguments: %s\n", strings.Join(fs.Args(), " "))
		return exitError
	}

	normFormat, err := report.ValidateFormat(*format)
	if err != nil {
		fmt.Fprintf(stderr, "kvgate diff: %v\n", err)
		return exitError
	}

	effectiveBasePath := *baseCfgPath
	effectiveHeadPath := *headCfgPath
	if effectiveBasePath == "" && effectiveHeadPath == "" {
		fmt.Fprintf(stderr, "kvgate diff: at least one of --base-config or --head-config is required\n")
		return exitError
	}
	if effectiveBasePath == "" {
		effectiveBasePath = effectiveHeadPath
	}
	if effectiveHeadPath == "" {
		effectiveHeadPath = effectiveBasePath
	}

	baseCfg, err := config.LoadFile(effectiveBasePath)
	if err != nil {
		fmt.Fprintf(stderr, "kvgate diff: base: %v\n", err)
		return exitError
	}
	headCfg, err := config.LoadFile(effectiveHeadPath)
	if err != nil {
		fmt.Fprintf(stderr, "kvgate diff: head: %v\n", err)
		return exitError
	}

	baseRes, err := evaluateTarget(baseCfg, *baseModelOverride, *basePromptOverride)
	if err != nil {
		fmt.Fprintf(stderr, "kvgate diff: base: %v\n", strings.ReplaceAll(err.Error(), "--model-config", "--base-model"))
		return exitError
	}
	headRes, err := evaluateTarget(headCfg, *headModelOverride, *headPromptOverride)
	if err != nil {
		fmt.Fprintf(stderr, "kvgate diff: head: %v\n", strings.ReplaceAll(err.Error(), "--model-config", "--head-model"))
		return exitError
	}

	maxDelta := headCfg.MaxVRAMDeltaPct
	if maxDelta == nil {
		maxDelta = baseCfg.MaxVRAMDeltaPct
	}
	diffRes, err := budget.Diff(baseRes, headRes, maxDelta)
	if err != nil {
		fmt.Fprintf(stderr, "kvgate diff: %v\n", err)
		return exitError
	}

	if err := report.WriteDiff(stdout, diffRes, normFormat); err != nil {
		fmt.Fprintf(stderr, "kvgate diff: %v\n", err)
		return exitError
	}
	if !diffRes.Passed {
		return exitFail
	}
	return exitPass
}

func evaluateTarget(cfg *config.Config, modelOverride, promptOverride string) (*budget.Result, error) {
	modelPath := cfg.ResolvedModelPath()
	if modelOverride != "" {
		modelPath = modelOverride
	}
	if modelPath == "" {
		return nil, fmt.Errorf("model_config is required (set in YAML or pass --model-config)")
	}
	checkpoint, revision := cfg.ResolvedCheckpoint(), cfg.ModelRevision
	if modelOverride != "" && modelPath != cfg.ResolvedModelPath() {
		checkpoint, revision = "", ""
	}
	spec, err := model.LoadInputs(modelPath, checkpoint, revision)
	if err != nil {
		return nil, err
	}

	if modelOverride != "" && modelOverride != cfg.ResolvedModelPath() && cfg.ParamsB != nil {
		spec.Warnings = append(spec.Warnings, "Replacement model retains params_b from YAML. Verify the parameter count for this model.")
	}
	promptEst, err := tokens.FromConfig(cfg, promptOverride)
	if err != nil {
		return nil, err
	}

	return budget.Evaluate(cfg, spec, promptEst)
}
