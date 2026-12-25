package planner

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"io"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func example(t *testing.T) *Session {
	t.Helper()
	s, err := New("")
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestComparisonAndFit(t *testing.T) {
	s := example(t)
	base := s.Initial
	a, err := s.Analyze(base, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !a.Result.Passed || a.Result.MaxSafeConcurr != 62 || a.Result.RemainingTokens != 7110 || !a.Result.Prompt.Estimated || a.Fit != 0 {
		t.Fatalf("unexpected initial result %+v", a)
	}
	if len(a.GPUs) != 22 || len(a.Precisions) != 6 {
		t.Fatalf("bad comparisons %+v", a)
	}
	for i, p := range a.GPUs {
		if (i > 0 && a.GPUs[i-1].Capacity > p.Capacity) || p.Label == "" || p.Passed != (p.Capacity >= a.Result.PeakVRAMGiB) || (p.Name == "l4-24gb" && p.Max != 6) {
			t.Fatalf("unexpected comparison %+v", p)
		}
	}
	for i, m := range s.Models {
		in := base
		in.Model = i
		in.Config.ParamsB = m.ParamsB
		in.Config.MaxModelLen = m.Context
		if _, err = s.Analyze(in, nil); err != nil {
			t.Fatalf("%s: %v", m.Name, err)
		}
	}
	in := base
	in.Config.Concurrency = 80
	limit, delta := 90., 5.
	in.Config.MaxVRAMPct = &limit
	base.Config.MaxVRAMDeltaPct = &delta
	for _, tc := range []struct {
		base *Scenario
		want int
	}{{nil, 54}, {&base, 17}} {
		a, err = s.Analyze(in, tc.base)
		if err != nil || a.Fit != tc.want {
			t.Fatalf("fit=%+v want %d, err=%v", a, tc.want, err)
		}
		fitted := in
		fitted.Config.Concurrency = a.Fit
		ok, err := s.Analyze(fitted, tc.base)
		if err != nil || !ok.Result.Passed || (ok.Diff != nil && !ok.Diff.Passed) {
			t.Fatalf("fit did not pass: %+v %v", ok, err)
		}
	}
	in.Config.OutputTokens = 8192
	a, err = s.Analyze(in, nil)
	if err != nil || a.Fit != 0 || a.Result.RemainingTokens != 0 {
		t.Errorf("context violation should not suggest a concurrency change")
	}
}

func TestTerminalSession(t *testing.T) {
	s := example(t)
	var out bytes.Buffer
	passed, err := s.Terminal(strings.NewReader("pin\ngpus\nprecision\nrequests 80\nfit\nrequests 0\nrestore\nq\n"), &out, false)
	if err != nil || !passed {
		t.Fatalf("terminal: %v\n%s", err, out.String())
	}
	for _, want := range []string{"h100-80gb", "int4", "KVG001", "reduce concurrency to 62", "concurrency must be", "vs pinned   PASS"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("missing %q", want)
		}
	}
	if strings.Contains(out.String(), "\x1b") {
		t.Error("escape sequence in plain output")
	}
	passed, err = s.Terminal(strings.NewReader("gpu l4-24gb\nq\n"), io.Discard, false)
	if err != nil || passed {
		t.Error("expected gate failure")
	}
}

func TestHostedPlanner(t *testing.T) {
	s := example(t)
	handler := s.Handler(&url.URL{Scheme: "https", Host: "planner.example"})
	for _, tc := range []struct {
		host, origin, site, path string
		want                     int
	}{
		{"planner.example", "https://planner.example", "same-origin", "/api/session", 200},
		{"planner.example", "http://planner.example", "", "/api/session", 403},
		{"planner.example", "https://other.example", "", "/api/session", 403},
		{"planner.example", "", "cross-site", "/api/session", 403},
		{"other.example", "", "", "/", 403},
		{"127.0.0.1:8787", "", "", "/api/session", 403},
		{"127.0.0.1:8787", "", "", "/healthz", 200},
	} {
		req := httptest.NewRequest("GET", "http://"+tc.host+tc.path, nil)
		req.Header.Set("Origin", tc.origin)
		req.Header.Set("Sec-Fetch-Site", tc.site)
		req.Header.Set("X-Forwarded-Host", "planner.example")
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, req)
		if w.Code != tc.want {
			t.Errorf("%+v: got %d", tc, w.Code)
		}
	}
}

func TestHTTPAndExport(t *testing.T) {
	s := example(t)
	const host = "127.0.0.1:8787"
	handler := s.Handler(&url.URL{Scheme: "http", Host: host})
	send := func(method, path, origin string, payload any) *httptest.ResponseRecorder {
		t.Helper()
		data, err := json.Marshal(payload)
		if err != nil {
			t.Fatal(err)
		}
		req := httptest.NewRequest(method, "http://"+host+path, bytes.NewReader(data))
		req.Header.Set("Origin", origin)
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, req)
		return w
	}
	paths := []string{"/", "/app.js", "/theme.js", "/style.css", "/api/session", "/favicon.svg", "/kvgate.svg", "/kvgate-dark.svg"}
	for _, path := range paths {
		w := send("GET", path, "", nil)
		if w.Code != 200 || w.Body.Len() == 0 {
			t.Fatalf("%s: %d", path, w.Code)
		}
	}
	data := request{Scenario: s.Initial, Base: &s.Initial}
	data.Scenario.Config.Concurrency = 9
	data.Scenario.Config.ModelConfig = "ignored.json"
	if w := send("POST", "/api/analyze", "https://example.org", data); w.Code != 403 {
		t.Fatal("accepted unrelated origin")
	}
	if w := send("POST", "/api/analyze", "", request{Scenario: Scenario{Model: -1}}); w.Code != 400 {
		t.Fatal("accepted invalid model")
	}
	w := send("POST", "/api/analyze", "http://"+host, data)
	var a Analysis
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &a) != nil || a.Diff == nil || a.Diff.DeltaPeakGiB != -7 {
		t.Fatalf("unexpected response %s", w.Body.String())
	}
	w = send("POST", "/api/export", "", data)
	z, err := zip.NewReader(bytes.NewReader(w.Body.Bytes()), int64(w.Body.Len()))
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	for _, file := range z.File {
		f, err := file.Open()
		if err != nil {
			t.Fatal(err)
		}
		content, err := io.ReadAll(f)
		f.Close()
		if err != nil {
			t.Fatal(err)
		}
		if file.Name != filepath.Base(file.Name) {
			t.Fatal("expected flat export")
		}
		if err = os.WriteFile(filepath.Join(dir, file.Name), content, 0600); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range []string{"check.json", "check.markdown", "check.csv", "check.sarif", "diff.json"} {
		if _, err := os.Stat(filepath.Join(dir, name)); err != nil {
			t.Fatal(err)
		}
	}
	local, err := New(filepath.Join(dir, "kvgate.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	r, err := local.Evaluate(local.Initial)
	if err != nil || r.PeakVRAMGiB != a.Result.PeakVRAMGiB || r.Prompt.Tokens != a.Result.Prompt.Tokens {
		t.Errorf("export changed the estimate")
	}
	localAnalysis, err := local.Analyze(local.Initial, nil)
	if err != nil {
		t.Fatal(err)
	}
	output, err := local.bundle(local.Initial, localAnalysis)
	if err != nil {
		t.Fatal(err)
	}
	localZip, err := zip.NewReader(bytes.NewReader(output), int64(len(output)))
	if err != nil || len(localZip.File) != 5 {
		t.Fatal("only YAML and reports should be included for local inputs")
	}
}

func TestExactZero(t *testing.T) {
	s := example(t)
	in := s.Initial
	zero := 0
	in.Config.PromptTokens = &zero
	content, err := s.YAML(in)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(content), "prompt_tokens: 0") || strings.Contains(string(content), "system-prompt-base.txt") {
		t.Error(string(content))
	}
	r, err := s.Evaluate(in)
	if err != nil || r.Prompt.Estimated || r.RemainingTokens != 7168 {
		t.Errorf("unexpected exact prompt: %+v", r)
	}
}
