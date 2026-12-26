//go:build teams

package team

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/Yashraj-Jangra/kvgate/internal/planner"
)

// Handler protects the entire application except the two fixed probes.
// Access grants come from the operator file and never from restored rows.
func (s *Store) Handler(public *url.URL, session *planner.Session, a Access) http.Handler {
	ready := func() error {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		var n int
		return s.db.QueryRowContext(ctx, "SELECT count(*) FROM projects").Scan(&n)
	}
	wrap := func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			m, ok := a.auth(r)
			if !ok {
				w.Header().Set("WWW-Authenticate", `Basic realm="kvgate"`)
				if strings.HasPrefix(r.URL.Path, "/api/v1/") {
					planner.APIError(w, 401, "authentication", "Authentication required.")
					return
				}
				http.Error(w, "authentication required", 401)
				return
			}
			switch r.URL.Path {
			case "/metrics":
				if m.Role != "admin" {
					http.Error(w, "administrator required", 403)
					return
				}
			case "/api/session":
				w.Header().Set("X-Kvgate-Team", "1")
			case "/api/team":
				if err := s.api(w, r, m, session, a.Days); err != nil {
					switch {
					case errors.Is(err, denied):
						http.Error(w, denied.Error(), 403)
					case errors.Is(err, invalid):
						http.Error(w, invalid.Error(), 400)
					case errors.Is(err, conflict):
						http.Error(w, conflict.Error(), 409)
					default:
						http.Error(w, "team storage unavailable", 503)
					}
				}
				return
			}
			next.ServeHTTP(w, r)
		})
	}
	return session.HostedHandler(public, wrap, ready)
}

func (s *Store) api(w http.ResponseWriter, r *http.Request, m Member, session *planner.Session, days int) error {
	var result any
	var err error
	switch r.Method {
	case "GET":
		q := r.URL.Query()
		switch {
		case q.Has("audit"):
			result, err = s.list(m, "", "", "")
		case q.Has("project"):
			if !identifier.MatchString(q.Get("project")) {
				return invalid
			}
			result, err = s.list(m, q.Get("project"), q.Get("kind"), q.Get("name"))
		default:
			var projects []string
			projects, err = s.projects(m)
			result = struct {
				ID, Role      string
				Projects      []string
				RetentionDays int
			}{m.ID, m.Role, projects, days}
		}
	case "POST":
		if r.Header.Get("X-Kvgate-Write") != "1" || !strings.EqualFold(r.Header.Get("Content-Type"), "application/json") {
			return denied
		}
		var c Change
		if !decode(http.MaxBytesReader(w, r.Body, 16<<10), &c) {
			return invalid
		}
		if m.Role == "guest" || !m.allows(c.Project) {
			return denied
		}
		if c.Action == "save" {
			if err = c.validate(session); err != nil {
				return err
			}
		} else if len(c.Data) > 0 {
			return invalid
		}
		if err = s.change(m, c); err != nil {
			return err
		}
		w.WriteHeader(204)
		return nil
	default:
		w.Header().Set("Allow", "GET, POST")
		http.Error(w, "method not allowed", 405)
		return nil
	}
	if err != nil {
		return err
	}
	w.Header().Set("Content-Type", "application/json")
	return json.NewEncoder(w).Encode(result)
}

// StartRetention runs on startup and then hourly, even on an idle server.
func (s *Store) StartRetention(days int, onError func()) (func(), error) {
	if err := s.expire(days); err != nil {
		return nil, err
	}
	stop := make(chan struct{})
	done := make(chan struct{})
	go func() {
		defer close(done)
		t := time.NewTicker(time.Hour)
		defer t.Stop()
		for {
			select {
			case <-stop:
				return
			case <-t.C:
				if s.expire(days) != nil {
					onError()
				}
			}
		}
	}()
	return func() { close(stop); <-done }, nil
}
