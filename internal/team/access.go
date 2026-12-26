//go:build teams

package team

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"regexp"
	"strings"
)

var identifier = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_.-]{0,63}$`)
var digest = regexp.MustCompile(`^[a-f0-9]{64}$`)

type Member struct {
	ID       string   `json:"id"`
	Role     string   `json:"role"`
	Projects []string `json:"projects,omitempty"`
	SHA      string   `json:"sha256,omitempty"`
	Subject  string   `json:"subject,omitempty"`
}
type Access struct {
	Members  []Member `json:"members"`
	ProxySHA string   `json:"proxy_sha256,omitempty"`
	Days     int      `json:"retention_days"`
}

func Key() (string, string, error) {
	var key [32]byte
	if _, err := rand.Read(key[:]); err != nil {
		return "", "", err
	}
	raw := hex.EncodeToString(key[:])
	return raw, hash(raw), nil
}
func hash(token string) string {
	d := sha256.Sum256([]byte(token))
	return hex.EncodeToString(d[:])
}

func Load(path string) (Access, error) {
	f, e := os.Open(path)
	if e != nil {
		return Access{}, e
	}
	defer f.Close()
	b, e := io.ReadAll(io.LimitReader(f, 65537))
	if e != nil || len(b) > 65536 {
		return Access{}, errors.New("cannot read team access file (64 KiB limit)")
	}
	return access(string(b))
}
func access(raw string) (Access, error) {
	d := json.NewDecoder(strings.NewReader(raw))
	d.DisallowUnknownFields()
	var a Access
	bad := errors.New("invalid team access file: check roles, unique identities, grants, hashes and retention")
	if d.Decode(&a) != nil || d.Decode(new(any)) != io.EOF || a.Days < 1 || a.Days > 3650 {
		return Access{}, bad
	}
	ids, keys, subjects := map[string]bool{}, map[string]bool{}, map[string]bool{}
	admin := false
	if a.ProxySHA != "" {
		if !digest.MatchString(a.ProxySHA) {
			return Access{}, bad
		}
		keys[a.ProxySHA] = true
	}
	for _, m := range a.Members {
		if !identifier.MatchString(m.ID) || ids[m.ID] || (m.SHA == "") == (m.Subject == "") {
			return Access{}, bad
		}
		ids[m.ID] = true
		if m.Subject != "" {
			if a.ProxySHA == "" || subjects[m.Subject] || strings.TrimSpace(m.Subject) != m.Subject || strings.ContainsAny(m.Subject, "\r\n,") {
				return Access{}, bad
			}
			subjects[m.Subject] = true
		} else {
			if !digest.MatchString(m.SHA) || keys[m.SHA] {
				return Access{}, bad
			}
			keys[m.SHA] = true
		}
		switch m.Role {
		case "admin":
			if len(m.Projects) != 0 {
				return Access{}, bad
			}
			admin = true
		case "guest", "editor":
			if len(m.Projects) == 0 {
				return Access{}, bad
			}
			for _, p := range m.Projects {
				if !identifier.MatchString(p) {
					return Access{}, bad
				}
			}
		default:
			return Access{}, bad
		}
	}
	if !admin {
		return Access{}, bad
	}
	return a, nil
}

func (m Member) allows(p string) bool {
	if m.Role == "admin" {
		return true
	}
	for _, v := range m.Projects {
		if v == p {
			return true
		}
	}
	return false
}
func equal(x, y string) bool { return subtle.ConstantTimeCompare([]byte(x), []byte(y)) == 1 }

func (a Access) auth(r *http.Request) (Member, bool) {
	h := r.Header
	if len(h.Values("Authorization")) > 1 {
		return Member{}, false
	}
	if len(h.Values("X-Kvgate-Subject"))+len(h.Values("X-Kvgate-Proxy")) > 0 {
		if len(h.Values("Authorization")) != 0 || len(h.Values("X-Kvgate-Subject")) != 1 || len(h.Values("X-Kvgate-Proxy")) != 1 || !digest.MatchString(h.Get("X-Kvgate-Proxy")) || !equal(hash(h.Get("X-Kvgate-Proxy")), a.ProxySHA) {
			return Member{}, false
		}
		for _, m := range a.Members {
			if m.Subject != "" && m.Subject == h.Get("X-Kvgate-Subject") {
				return m, true
			}
		}
		return Member{}, false
	}
	user, key, basic := r.BasicAuth()
	if !basic {
		var ok bool
		key, ok = strings.CutPrefix(h.Get("Authorization"), "Bearer ")
		if !ok {
			return Member{}, false
		}
	}
	if !digest.MatchString(key) {
		return Member{}, false
	}
	sum := hash(key)
	for _, m := range a.Members {
		if equal(sum, m.SHA) && (!basic || user == m.ID) {
			return m, true
		}
	}
	return Member{}, false
}
