package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/Yashraj-Jangra/kvgate/internal/budget"
	"github.com/Yashraj-Jangra/kvgate/internal/planner"
)

func runList(args []string, out, stderr io.Writer) int {
	flags := flag.NewFlagSet("list", flag.ContinueOnError)
	flags.SetOutput(stderr)
	format := flags.String("format", "table", "table or json")
	if err := flags.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return exitPass
		}
		return exitError
	}
	if flags.NArg() != 0 || (*format != "json" && *format != "table") {
		fmt.Fprintln(stderr, "usage: kvgate list [--format table|json]")
		return exitError
	}
	s, err := planner.New("")
	if err == nil {
		presets := budget.ListPresets()
		if *format == "json" {
			err = json.NewEncoder(out).Encode(map[string]any{"models": s.Models, "presets": presets, "units": "1 GiB = 1024^3 bytes"})
		} else {
			var buf strings.Builder
			fmt.Fprintln(&buf, "Nominal device budgets (1 GiB = 1024^3 bytes). Verify usable capacity and precision support.")
			for _, p := range presets {
				fmt.Fprintf(&buf, "  %-20s %-24s %3.0f GiB\n", p.Name, p.Label, p.VRAMGiB)
			}
			fmt.Fprintln(&buf, "\nPlanner examples (starting context in tokens)")
			for i, m := range s.Models {
				fmt.Fprintf(&buf, "  %2d  %-24s %6d   testdata/%s\n", i+1, m.Name, m.Context, m.File)
			}
			_, err = io.WriteString(out, buf.String())
		}
	}
	if err != nil {
		fmt.Fprintln(stderr, err)
		return exitError
	}
	return exitPass
}

// The public origin may differ from the listener when Docker or a proxy
// forwards traffic. Never derive it from untrusted forwarded headers.
func webOrigin(raw string) (*url.URL, error) {
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" ||
		u.User != nil || strings.ContainsAny(raw, "?#*") || (u.Path != "" && u.Path != "/") ||
		u.RawPath != "" || strings.HasSuffix(u.Host, ":") {
		return nil, fmt.Errorf("expected an HTTP(S) origin such as https://planner.example.com")
	}
	if port := u.Port(); port != "" {
		n, err := strconv.ParseUint(port, 10, 16)
		if err != nil || n == 0 {
			return nil, fmt.Errorf("invalid origin port")
		}
		if (u.Scheme == "http" && n == 80) || (u.Scheme == "https" && n == 443) {
			u.Host = strings.TrimSuffix(u.Host, ":"+port)
		} else {
			u.Host = net.JoinHostPort(u.Hostname(), strconv.Itoa(int(n)))
		}
	}
	u.Host = strings.ToLower(u.Host)
	u.Path = ""
	return u, nil
}

func runPlanner(mode string, args []string, stdin io.Reader, out, stderr io.Writer) int {
	flags := flag.NewFlagSet(mode, flag.ContinueOnError)
	flags.SetOutput(stderr)
	path := flags.String("config", "", "local YAML budget (default: bundled Llama 3 example)")
	modelPath := flags.String("model-config", "", "start from a local model config.json instead of YAML")
	total := flags.String("params-b", "", "total resident parameters in billions for --model-config")
	port := 8787
	bind := "127.0.0.1"
	var origin string
	var probe, fullscreen bool
	if mode == "tui" {
		flags.BoolVar(&fullscreen, "fullscreen", false, "live panels and keyboard control on interactive terminals")
	}
	if mode == "web" {
		flags.IntVar(&port, "port", port, "listening port (0 picks a free port)")
		flags.StringVar(&bind, "bind", bind, "127.0.0.1 for local use or 0.0.0.0 for containers")
		flags.StringVar(&origin, "origin", os.Getenv("KVGATE_ORIGIN"), "external HTTP(S) origin, defaults to local access")
		flags.BoolVar(&probe, "healthcheck", false, "check the local web server on --port and exit")
	}
	if err := flags.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return exitPass
		}
		return exitError
	}
	fail := func(err error) int { fmt.Fprintf(stderr, "kvgate %s: %v\n", mode, err); return exitError }
	if flags.NArg() != 0 {
		return fail(fmt.Errorf("unexpected arguments: %v", flags.Args()))
	}
	if (bind != "127.0.0.1" && bind != "0.0.0.0") || port < 0 || port > 65535 {
		return fail(fmt.Errorf("expected --bind 127.0.0.1 or 0.0.0.0 and a port from 0 to 65535"))
	}
	if probe {
		client := http.Client{Timeout: 2 * time.Second}
		resp, err := client.Get(fmt.Sprintf("http://127.0.0.1:%d/healthz", port))
		if err != nil {
			return fail(err)
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			return fail(fmt.Errorf("health check: %s", resp.Status))
		}
		return exitPass
	}
	var public *url.URL
	if origin != "" {
		var err error
		public, err = webOrigin(origin)
		if err != nil {
			return fail(err)
		}
	}
	if *path != "" && *modelPath != "" {
		return fail(fmt.Errorf("choose either --config or --model-config"))
	}
	var params *float64
	if *total != "" {
		if *modelPath == "" {
			return fail(fmt.Errorf("--params-b requires --model-config"))
		}
		n, err := strconv.ParseFloat(*total, 64)
		if err != nil {
			return fail(fmt.Errorf("invalid --params-b: %w", err))
		}
		params = &n
	}
	color := mode == "tui" && terminalDevice(stdin) && terminalDevice(out) &&
		os.Getenv("NO_COLOR") == "" && os.Getenv("TERM") != "dumb"
	stop := func() {}
	if color {
		stop = startLoading(out, os.Getenv("KVGATE_REDUCED_MOTION") != "1")
	}
	var s *planner.Session
	var err error
	if *modelPath != "" {
		s, err = planner.FromModel(*modelPath, params)
	} else {
		s, err = planner.New(*path)
	}
	stop()
	if err != nil {
		return fail(err)
	}
	if mode == "tui" {
		run := s.Terminal
		if fullscreen {
			run = s.Fullscreen
		}
		passed, err := run(stdin, out, color)
		if err != nil {
			return fail(err)
		}
		if !passed {
			return exitFail
		}
		return exitPass
	}
	ln, err := net.Listen("tcp4", net.JoinHostPort(bind, strconv.Itoa(port)))
	if err != nil {
		return fail(err)
	}
	defer ln.Close()
	if public == nil {
		public, err = webOrigin(fmt.Sprintf("http://127.0.0.1:%d", ln.Addr().(*net.TCPAddr).Port))
		if err != nil {
			return fail(err)
		}
	}
	handler := s.Handler(public)
	db, hasDB := os.LookupEnv("KVGATE_DB")
	access, hasFile := os.LookupEnv("KVGATE_TEAM_FILE")
	if hasDB || hasFile {
		if db == "" || access == "" || *path != "" || *modelPath != "" {
			return fail(fmt.Errorf("team mode requires KVGATE_DB and KVGATE_TEAM_FILE with the built-in catalog"))
		}
		if public.Scheme != "https" && public.Hostname() != "127.0.0.1" && public.Hostname() != "localhost" {
			return fail(fmt.Errorf("team access requires HTTPS or a loopback origin"))
		}
		var closeTeam func()
		handler, closeTeam, err = teamHandler(s, public, db, access, stderr)
		if err != nil {
			return fail(err)
		}
		defer closeTeam()
	}
	srv := http.Server{Handler: handler, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 10 * time.Second, WriteTimeout: 15 * time.Second, IdleTimeout: time.Minute}
	fmt.Fprintf(out, "kvgate planner  %s/  (Ctrl+C to stop)\n", public)
	if err := srv.Serve(ln); err != nil && err != http.ErrServerClosed {
		return fail(err)
	}
	return exitPass
}
