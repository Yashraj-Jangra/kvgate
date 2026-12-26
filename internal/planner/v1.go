package planner

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"io"
	"mime"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/Yashraj-Jangra/kvgate/internal/budget"
)

//go:embed openapi.json
var contract []byte

// Only the fixed input subset of the embedded spec is interpreted here.
// Unknown schema forms fail closed. Output contracts are tested separately.
type inputRule struct {
	Type                               string
	Ref                                string `json:"$ref"`
	Properties                         map[string]inputRule
	Required                           []string
	Enum                               []string
	MinLength, MaxLength               int
	Minimum, Maximum, ExclusiveMinimum *float64
}

var rules = func() map[string]inputRule {
	var doc struct {
		Components struct{ Schemas map[string]json.RawMessage }
	}
	if err := json.Unmarshal(contract, &doc); err != nil {
		panic(err)
	}
	out := map[string]inputRule{}
	for _, k := range []string{"Plan", "Check", "Diff", "Optimize", "Simulate"} {
		var v inputRule
		if err := json.Unmarshal(doc.Components.Schemas[k], &v); err != nil {
			panic(err)
		}
		out[k] = v
	}
	return out
}()

func (rule inputRule) accept(d *json.Decoder) bool {
	if rule.Ref != "" {
		rule = rules[strings.TrimPrefix(rule.Ref, "#/components/schemas/")]
	}
	v, err := d.Token()
	if err != nil {
		return false
	}
	if len(rule.Enum) > 0 {
		for _, opt := range rule.Enum {
			if v == opt {
				return true
			}
		}
		return false
	}
	switch rule.Type {
	case "object":
		if v != json.Delim('{') {
			return false
		}
		seen := map[string]bool{}
		for d.More() {
			key, e := d.Token()
			k, ok := key.(string)
			if !ok || e != nil || seen[k] || !rule.Properties[k].accept(d) {
				return false
			}
			seen[k] = true
		}
		for _, k := range rule.Required {
			if !seen[k] {
				return false
			}
		}
		end, e := d.Token()
		return e == nil && end == json.Delim('}')
	case "string":
		s, ok := v.(string)
		length := utf8.RuneCountInString(s)
		return ok && length >= rule.MinLength && length <= rule.MaxLength
	case "boolean":
		_, ok := v.(bool)
		return ok
	case "integer", "number":
		n, ok := v.(json.Number)
		if !ok {
			return false
		}
		if rule.Type == "integer" {
			if _, e := n.Int64(); e != nil {
				return false
			}
		}
		x, e := n.Float64()
		return e == nil && (rule.Minimum == nil || x >= *rule.Minimum) && (rule.Maximum == nil || x <= *rule.Maximum) && (rule.ExclusiveMinimum == nil || x > *rule.ExclusiveMinimum)
	}
	return false
}

// APIError writes the same JSON error envelope from routes and authentication middleware.
func APIError(w http.ResponseWriter, status int, code, message string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(map[string]any{"error": map[string]string{"code": code, "message": message}})
}

func (s *Session) apiV1(ready func() error) http.HandlerFunc {
	// Local startup files are never part of the public catalog.
	if s.local {
		demo, err := New("")
		if err != nil {
			return func(w http.ResponseWriter, _ *http.Request) { APIError(w, 503, "unavailable", "Catalog unavailable.") }
		}
		s = demo
	}
	return func(w http.ResponseWriter, r *http.Request) {
		op := strings.TrimPrefix(r.URL.Path, "/api/v1/")
		schema := map[string]string{"check": "Check", "diff": "Diff", "optimize": "Optimize", "simulate": "Simulate"}[op]
		method := "GET"
		if schema != "" {
			method = "POST"
		} else if op != "models" && op != "hardware" && op != "health" && op != "openapi.json" {
			APIError(w, 404, "not_found", "Unknown v1 operation.")
			return
		}
		if r.Method != method {
			w.Header().Set("Allow", method)
			APIError(w, 405, "method", "Expected "+method+".")
			return
		}
		w.Header().Set("Content-Type", "application/json")
		if op != "models" && op != "hardware" && r.URL.RawQuery != "" {
			APIError(w, 400, "query", "Unexpected query parameter.")
			return
		}
		var data any
		switch op {
		case "openapi.json":
			w.Write(contract)
			return
		case "health":
			if ready != nil && ready() != nil {
				APIError(w, 503, "unavailable", "Planner unavailable.")
				return
			}
			data = map[string]string{"status": "ok"}
		case "models", "hardware":
			page, ok := s.page(op, r.URL.RawQuery)
			if !ok {
				APIError(w, 400, "query", "Use offset >= 0 and limit 1–100.")
				return
			}
			data = page
		default:
			media, params, e := mime.ParseMediaType(r.Header.Get("Content-Type"))
			if e != nil || media != "application/json" || (params["charset"] != "" && !strings.EqualFold(params["charset"], "utf-8")) {
				APIError(w, 415, "media_type", "Use UTF-8 application/json.")
				return
			}
			b, e := io.ReadAll(http.MaxBytesReader(w, r.Body, 64<<10))
			if e != nil {
				APIError(w, 413, "body_limit", "Read up to 64 KiB of JSON.")
				return
			}
			d := json.NewDecoder(bytes.NewReader(b))
			d.UseNumber()
			var req apiRequest
			if !utf8.Valid(b) || !rules[schema].accept(d) || d.Decode(new(any)) != io.EOF || json.Unmarshal(b, &req) != nil {
				APIError(w, 400, "invalid_request", "Check required fields, types and ranges in /api/v1/openapi.json.")
				return
			}
			data, e = s.compute(op, req)
			if e != nil {
				APIError(w, 422, "invalid_plan", "Check model and hardware IDs, precision, placement and token limits.")
				return
			}
		}
		json.NewEncoder(w).Encode(map[string]any{"api_version": "v1", "version": s.Version, "data": data})
	}
}

func (s *Session) page(op, raw string) (any, bool) {
	q, e := url.ParseQuery(raw)
	if e != nil {
		return nil, false
	}
	offset, limit := 0, 20
	for k, v := range q {
		n, err := strconv.ParseInt(v[0], 10, 32)
		if err != nil || len(v) > 1 || n < 0 {
			return nil, false
		}
		switch k {
		case "offset":
			offset = int(n)
		case "limit":
			if n < 1 || n > 100 {
				return nil, false
			}
			limit = int(n)
		default:
			return nil, false
		}
	}
	items := []any{}
	if op == "models" {
		for _, m := range s.Models {
			items = append(items, map[string]any{"id": strings.TrimSuffix(m.File, ".json"), "name": m.Name, "context": m.Context, "params_b": m.ParamsB})
		}
	} else {
		for _, g := range budget.ListPresets() {
			items = append(items, map[string]any{"id": g.Name, "name": g.Label, "vram_gib": g.VRAMGiB, "note": g.Note})
		}
	}
	start := min(offset, len(items))
	end := min(start+limit, len(items))
	var next any
	if end < len(items) {
		next = end
	}
	return map[string]any{"items": items[start:end], "offset": offset, "total": len(items), "next_offset": next}, true
}
