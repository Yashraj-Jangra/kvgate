package planner

import (
	"archive/zip"
	"bytes"
	"embed"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"net/url"
	"strings"
	"sync/atomic"

	"github.com/Yashraj-Jangra/kvgate/internal/report"
	"github.com/Yashraj-Jangra/kvgate/testdata"
)

//go:embed web
var assets embed.FS

type request struct {
	Experiment Experiment
	Rank       string
	AllowInt8  bool
	Scenario   Scenario
	Base       *Scenario
}

func (s *Session) Handler(public *url.URL) http.Handler {
	return s.HostedHandler(public, nil, nil)
}

// HostedHandler runs optional authentication inside the existing origin guard.
func (s *Session) HostedHandler(public *url.URL, wrap func(http.Handler) http.Handler, ready func() error) http.Handler {
	var requests atomic.Uint64
	mux := http.NewServeMux()
	api := s.apiV1(ready)
	mux.HandleFunc("GET /metrics", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain; version=0.0.4; charset=utf-8")
		fmt.Fprintf(w, "# TYPE kvgate_requests_total counter\nkvgate_requests_total %d\n# TYPE kvgate_up gauge\nkvgate_up 1\n", requests.Load())
	})
	web, _ := fs.Sub(assets, "web")
	mux.Handle("GET /", http.FileServerFS(web))
	mux.HandleFunc("GET /api/session", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(s)
	})
	post := func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Content-Type") != "application/json" {
			http.Error(w, "JSON required", http.StatusUnsupportedMediaType)
			return
		}
		if r.URL.Path == "/api/calibrate" {
			compareRecording(w, r)
			return
		}
		dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 128<<10))
		dec.DisallowUnknownFields()
		var req request
		if r.URL.Path == "/api/simulate" {
			req.Experiment = DefaultExperiment()
		}
		if err := dec.Decode(&req); err != nil || dec.Decode(new(any)) != io.EOF {
			http.Error(w, "Check the number fields and try again.", 400)
			return
		}
		local, err := s.withModels(&req)
		if err != nil {
			http.Error(w, err.Error(), 400)
			return
		}
		if r.URL.Path == "/api/simulate" {
			report, err := local.Simulate(req.Scenario, req.Experiment)
			if err != nil {
				http.Error(w, err.Error(), 400)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			json.NewEncoder(w).Encode(report)
			return
		}
		if r.URL.Path == "/api/optimize" {
			choices, err := local.Choices(req.Scenario, req.Rank, req.AllowInt8)
			if err != nil {
				http.Error(w, err.Error(), 400)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			json.NewEncoder(w).Encode(choices)
			return
		}
		a, err := local.Analyze(req.Scenario, req.Base)
		if err != nil {
			http.Error(w, err.Error(), 400)
			return
		}
		if r.URL.Path == "/api/export" {
			data, err := local.bundle(req.Scenario, a)
			if err != nil {
				http.Error(w, err.Error(), 500)
				return
			}
			w.Header().Set("Content-Type", "application/zip")
			w.Header().Set("Content-Disposition", "attachment; filename=kvgate.zip")
			w.Write(data)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/api/grid" {
			json.NewEncoder(w).Encode(local.Grid(req.Scenario, req.Base))
			return
		}
		if r.URL.Path == "/api/csv" {
			w.Header().Set("Content-Type", "text/csv; charset=utf-8")
			w.Header().Set("Content-Disposition", "attachment; filename=check.csv")
			_ = report.WriteCSV(w, a.Result, a.Diff)
			return
		}
		json.NewEncoder(w).Encode(a)
	}
	mux.HandleFunc("POST /api/analyze", post)
	mux.HandleFunc("POST /api/simulate", post)
	mux.HandleFunc("POST /api/calibrate", post)
	mux.HandleFunc("POST /api/export", post)
	mux.HandleFunc("POST /api/csv", post)
	mux.HandleFunc("POST /api/grid", post)
	mux.HandleFunc("POST /api/optimize", post)
	var handler http.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/api/v1/") {
			api(w, r)
			return
		}
		mux.ServeHTTP(w, r)
	})
	if wrap != nil {
		handler = wrap(handler)
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet && r.URL.Path == "/readyz" {
			w.Header().Set("Cache-Control", "no-store")
			if ready != nil && ready() != nil {
				http.Error(w, "not ready", 503)
				return
			}
			fmt.Fprintln(w, "ready")
			return
		}
		// The container probes its own loopback port, even behind a TLS proxy.
		if r.Method == http.MethodGet && r.URL.Path == "/healthz" {
			w.Header().Set("Cache-Control", "no-store")
			fmt.Fprintln(w, "ok")
			return
		}
		host := strings.ToLower(r.Host)
		allowed := host == public.Host
		if public.Hostname() == "127.0.0.1" {
			allowed = allowed || host == "localhost"+strings.TrimPrefix(public.Host, "127.0.0.1")
		}
		origin := r.Header.Get("Origin")
		if !allowed || (origin != "" && origin != public.Scheme+"://"+host) || r.Header.Get("Sec-Fetch-Site") == "cross-site" {
			if strings.HasPrefix(r.URL.Path, "/api/v1/") {
				APIError(w, 403, "origin", "Unexpected host or origin.")
				return
			}
			http.Error(w, "unexpected host or origin (check KVGATE_ORIGIN)", http.StatusForbidden)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; object-src 'none'; frame-ancestors 'none'; base-uri 'none'; style-src 'self' 'unsafe-inline'")
		if r.URL.Path != "/metrics" {
			requests.Add(1)
		}
		handler.ServeHTTP(w, r)
	})
}

// Include only bundled fixtures. Local prompt text and model contents stay on disk.
func (s *Session) bundle(in Scenario, a *Analysis) ([]byte, error) {
	cfg, err := s.YAML(in)
	if err != nil {
		return nil, err
	}
	files := []string{}
	if in.Upload == "" && (!s.local || in.Model != 0) {
		files = append(files, s.Models[in.Model].File)
	}
	if !s.local && in.Config.PromptTokens == nil {
		files = append(files, s.Initial.Config.PromptFile)
	}
	var buf bytes.Buffer
	z := zip.NewWriter(&buf)
	add := func(name string, data []byte) error {
		w, err := z.Create(name)
		if err != nil {
			return err
		}
		_, err = w.Write(data)
		return err
	}
	if err := add("kvgate.yaml", cfg); err != nil {
		return nil, err
	}
	if in.Upload != "" {
		if err := add("imported.json", []byte(in.Upload)); err != nil {
			return nil, err
		}
	}
	for _, name := range files {
		data, err := fixtures.Files.ReadFile(name)
		if err != nil {
			return nil, err
		}
		if err = add(name, data); err != nil {
			return nil, err
		}
	}
	cw, err := z.Create("check.csv")
	if err != nil {
		return nil, err
	}
	if err = report.WriteCSV(cw, a.Result, a.Diff); err != nil {
		return nil, err
	}
	for _, format := range []string{report.FormatJSON, report.FormatMarkdown, report.FormatSARIF} {
		w, err := z.Create(fmt.Sprintf("check.%s", format))
		if err != nil {
			return nil, err
		}
		if err = report.WriteCheck(w, a.Result, format); err != nil {
			return nil, err
		}
	}
	if a.Diff != nil {
		w, err := z.Create("diff.json")
		if err != nil {
			return nil, err
		}
		if err = report.WriteDiff(w, a.Diff, report.FormatJSON); err != nil {
			return nil, err
		}
	}
	if err := z.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}
