package planner

import (
	"encoding/json"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

func TestV1Contract(t *testing.T) {
	s, e := New("")
	if e != nil {
		t.Fatal(e)
	}
	u, _ := url.Parse("http://127.0.0.1:8787")
	h := s.Handler(u)
	plan := `{"model":"llama3-8b"}`
	for _, tc := range []struct {
		path, body string
		status     int
		match      string
	}{
		{"models?limit=1", "", 200, "next_offset"},
		{"models?offset=2147483647", "", 200, `"items":[]`},
		{"hardware?limit=101", "", 400, "query"},
		{"models?offset=0&offset=1", "", 400, "query"},
		{"health", "", 200, "ok"},
		{"check", "", 405, "method"},
		{"check", `{"plan":` + plan + `}`, 200, `"passed":true`},
		{"check", `{"plan":{"model":"llama3-8b","gpu":"t4-16gb"}}`, 200, `"passed":false`},
		{"check", `{"plan":{"model":"missing"}}`, 422, "invalid_plan"},
		{"check", `{"plan":{"model":"llama3-8b","gpu":""}}`, 400, "invalid_request"},
		{"check", `{"plan":{"model":"` + strings.Repeat("a", 129) + `"}}`, 400, "invalid_request"},
		{"check", `{"plan":{"model":"` + strings.Repeat("é", 128) + `"}}`, 422, "invalid_plan"},
		{"check", `{"plan":{"model":"llama3-8b","model":"second"}}`, 400, "invalid_request"},
		{"check", `{"plan":{"model":"llama3-8b","prompt_file":"x"}}`, 400, "invalid_request"},
		{"check", `{"plan":{"model":"llama3-8b","gpu_count":65}}`, 400, "invalid_request"},
		{"check", `{"plan":null}`, 400, "invalid_request"},
		{"check", `{}{}`, 400, "invalid_request"},
		{"check", strings.Repeat(" ", 65537), 413, "body_limit"},
		{"diff", `{"base":` + plan + `,"head":` + plan + `}`, 200, "delta_peak_pct"},
		{"optimize", `{"plan":` + plan + `}`, 200, "accepted"},
		{"simulate", `{"plan":` + plan + `,"requests":3}`, 200, `"requests":3`},
		{"unknown", "", 404, "not_found"},
	} {
		method := "GET"
		if tc.body != "" {
			method = "POST"
		}
		r := httptest.NewRequest(method, u.String()+"/api/v1/"+tc.path, strings.NewReader(tc.body))
		r.Header.Set("Content-Type", "application/json; charset=utf-8")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != tc.status || !json.Valid(w.Body.Bytes()) || !strings.Contains(w.Body.String(), tc.match) {
			t.Errorf("%s: %d %.150s", tc.path, w.Code, w.Body.String())
		}
	}
}
