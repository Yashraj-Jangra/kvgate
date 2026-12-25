package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"github.com/Yashraj-Jangra/kvgate/internal/catalog"
	"io"
	"os"
)

func runCatalog(args []string, out, stderr io.Writer) int {
	fail := func(err error) int { fmt.Fprintln(stderr, "kvgate catalog:", err); return exitError }
	if len(args) == 0 {
		return fail(fmt.Errorf("expected search, info, snapshot or update"))
	}
	cmd := args[0]
	flags := flag.NewFlagSet("catalog "+cmd, flag.ContinueOnError)
	flags.SetOutput(stderr)
	if cmd == "update" {
		endpoint := flags.String("url", "", "trusted HTTPS catalog URL")
		digest := flags.String("sha256", "", "expected digest from trusted publisher")
		path := flags.String("output", "", "new local file")
		if err := flags.Parse(args[1:]); err != nil {
			if err == flag.ErrHelp {
				return exitPass
			}
			return exitError
		}
		if flags.NArg() != 0 {
			return fail(fmt.Errorf("unexpected arguments"))
		}
		if err := catalog.Update(*endpoint, *digest, *path, os.Getenv("KVGATE_CATALOG_TOKEN"), nil); err != nil {
			return fail(err)
		}
		return exitPass
	}
	file := flags.String("file", "", "local reference snapshot")
	format := flags.String("format", "table", "table or json")
	if err := flags.Parse(args[1:]); err != nil {
		if err == flag.ErrHelp {
			return exitPass
		}
		return exitError
	}
	if (*format != "table" && *format != "json") || !(cmd == "info" && flags.NArg() == 1 || cmd == "search" && flags.NArg() <= 1 || cmd == "snapshot" && flags.NArg() == 0) {
		return fail(fmt.Errorf("usage: catalog search [query] | info ID | snapshot"))
	}
	s, err := catalog.Load(*file)
	if err != nil {
		return fail(err)
	}
	if cmd != "snapshot" {
		s = s.Find(flags.Arg(0), cmd == "info")
	}
	if len(s.Records) == 0 {
		return fail(fmt.Errorf("no matching records"))
	}
	if *format == "json" || cmd == "snapshot" {
		err = json.NewEncoder(out).Encode(s)
	} else {
		_, err = fmt.Fprintf(out, "Catalog %q · nominal budgets · 1 GiB = 1024^3 bytes\n", s.Revision)
		for _, r := range s.Records {
			if err != nil {
				break
			}
			details := r.Notes
			if r.Kind == "device" {
				details = fmt.Sprintf("%g GiB · %s", r.GiB, r.Notes)
			}
			if r.Kind == "model" {
				details = r.Task + " · " + r.License + " · " + r.Fixture
			}
			_, err = fmt.Fprintf(out, "%-26q %-26q %q\n", r.ID, r.Label, details)
			if err == nil && cmd == "info" {
				_, err = fmt.Fprintf(out, "Source %q\nRevision %q · checked %s\n", r.Source, r.Revision, r.Verified)
			}
		}
	}
	if err != nil {
		return fail(err)
	}
	return exitPass
}
