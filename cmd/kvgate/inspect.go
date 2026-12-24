package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"

	"github.com/Yashraj-Jangra/kvgate/internal/model"
)

func runInspect(args []string, out, stderr io.Writer) int {
	fs := flag.NewFlagSet("inspect", flag.ContinueOnError)
	fs.SetOutput(stderr)
	format := fs.String("format", "table", "table or json")
	fs.Usage = func() {
		fmt.Fprintln(stderr, "usage: kvgate inspect [--format table|json] model.safetensors.index.json")
	}
	if err := fs.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return exitPass
		}
		return exitError
	}
	if fs.NArg() != 1 || (*format != "table" && *format != "json") {
		fs.Usage()
		return exitError
	}
	fail := func(err error) int { fmt.Fprintln(stderr, "kvgate inspect:", err); return exitError }
	file, err := os.Open(fs.Arg(0))
	if err != nil {
		return fail(err)
	}
	defer file.Close()
	info, err := model.InspectIndex(file)
	if err != nil {
		return fail(err)
	}
	const units = "1 GiB = 1024^3 bytes"
	const note = "Index metadata only. Shards unverified. Runtime VRAM, overhead, parameters and tokens are not estimated."
	if *format == "json" {
		err = json.NewEncoder(out).Encode(struct {
			model.CheckpointIndex
			Source string `json:"source"`
			Units  string `json:"units"`
			Note   string `json:"note"`
		}{info, "metadata.total_size", units, note})
	} else {
		_, err = fmt.Fprintf(out, "Safetensors index\n  Declared size   %.3f GiB (%d bytes)\n  Tensors         %d\n  Shards          %d\n%s\n%s\n",
			info.DeclaredGiB, info.DeclaredBytes, info.Tensors, info.Shards, units, note)
	}
	if err != nil {
		return fail(err)
	}
	return exitPass
}
