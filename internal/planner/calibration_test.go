package planner

import (
	"encoding/json"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"
)

func TestCalibrateStateless(t *testing.T) {
	s := example(t)
	u, _ := url.Parse("http://localhost:8787")
	h := s.Handler(u)
	call := func(body, origin string) *httptest.ResponseRecorder {
		req := httptest.NewRequest("POST", u.String()+"/api/calibrate", strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Origin", origin)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)
		return w
	}
	b, err := os.ReadFile("../../examples/staging.json")
	if err != nil {
		t.Fatal(err)
	}
	data := `{"recording":` + string(b) + "}"
	w := call(data, u.String())
	if w.Code != 200 || !json.Valid(w.Body.Bytes()) || !strings.Contains(w.Body.String(), `"mean_residual_gib":2`) || !strings.Contains(w.Body.String(), `"reset":true`) {
		t.Fatal(w.Body)
	}
	if call(data, "https://other.invalid").Code != 403 {
		t.Fatal("origin")
	}
	for _, bad := range []string{`{"url":"http://example.invalid"}`, `{"prompt":"private"}`, `{}`, strings.Repeat("x", 1<<20+1)} {
		if badResponse := call(bad, u.String()); badResponse.Code != 400 || strings.Contains(badResponse.Body.String(), "private") {
			t.Fatal(badResponse.Code)
		}
	}
}
