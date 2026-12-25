package planner

import (
	"bytes"
	"encoding/json"
	"net/http/httptest"
	"net/url"
	"testing"
)

func TestSimulationEndpoint(t *testing.T) {
	s := example(t)
	u, _ := url.Parse("http://localhost:8787")
	handler := s.Handler(u)
	test := func(input, origin string) *httptest.ResponseRecorder {
		b, _ := json.Marshal(s.Initial)
		data := `{"Scenario":` + string(b) + `,"Experiment":` + input + `}`
		req := httptest.NewRequest("POST", u.String()+"/api/simulate", bytes.NewBufferString(data))
		req.Header.Set("Origin", origin)
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, req)
		return w
	}
	r, err := s.Simulate(s.Initial, DefaultExperiment())
	if err != nil {
		t.Fatal(err)
	}
	want, _ := json.Marshal(r)
	w := test("{}", u.String())
	if w.Code != 200 || !bytes.Equal(bytes.TrimSpace(w.Body.Bytes()), want) {
		t.Fatalf("parity failed %d", w.Code)
	}
	for _, bad := range []string{`{"profile":{"steps":99999}}`, `{"trace":[]}`, `{"trace":[{"text":"private"}]}`, `{"prices":{"provider":"missing date"}}`} {
		if w := test(bad, u.String()); w.Code != 400 {
			t.Fatal(bad, w.Code)
		}
	}
	if w := test("{}", "https://other.invalid"); w.Code != 403 {
		t.Fatal(w.Code)
	}
}
