package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/Yashraj-Jangra/kvgate/internal/model"
)

func runInspect(args []string, out, stderr io.Writer) int {
	fs := flag.NewFlagSet("inspect", flag.ContinueOnError)
	fs.SetOutput(stderr)
	format := fs.String("format", "table", "table or json")
	verify := fs.Bool("verify", false, "open and verify all local shards")
	fs.Usage = func() {
		fmt.Fprintln(stderr, "usage: kvgate inspect [--format table|json] [--verify] model.safetensors.index.json|model.safetensors|model.gguf")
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
	if *verify || strings.HasSuffix(fs.Arg(0), ".safetensors") || strings.HasSuffix(fs.Arg(0), ".gguf") {
		p, err := model.MeasureCheckpoint(fs.Arg(0))
		if err != nil {
			return fail(err)
		}
		const units = "1 GiB = 1024^3 bytes"
		const note = "Measured serialized tensors only. Shared weights count once if stored once. Packed weights and scales count as stored. Runtime VRAM, overhead, parameters and tokens are not estimated."
		gib := float64(p.Bytes) / (1 << 30)
		if *format == "json" {
			err = json.NewEncoder(out).Encode(struct {
				*model.Payload
				GiB   float64 `json:"payload_gib"`
				Units string  `json:"units"`
				Note  string  `json:"note"`
			}{p, gib, units, note})
		} else {
			declared := ""
			if p.Declared != 0 {
				declared = fmt.Sprintf("  Verified index  %d bytes\n", p.Declared)
			}
			_, err = fmt.Fprintf(out, "%s %s\n  Measured        %.6f GiB (%d bytes)\n%s  Tensors         %d in %d file(s)\n  Bytes by type   %v\n%s\n%s\n", p.Format, p.Architecture, gib, p.Bytes, declared, p.Tensors, p.Shards, p.ByType, units, note)
		}
		if err != nil {
			return fail(err)
		}
		return exitPass
	}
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
