//go:build teams

package team

import (
	"database/sql"
	"encoding/json"
	"errors"
	"time"
)

var (
	denied   = errors.New("access denied")
	invalid  = errors.New("invalid project, item or action")
	conflict = errors.New("project or item changed, name taken or limit reached")
)

type Change struct {
	Action, Project, Kind, Name string
	Data                        json.RawMessage
}
type Event struct {
	ID, Created                        int64
	Actor, Action, Project, Kind, Name string
	Data                               json.RawMessage `json:",omitempty"`
}

func (s *Store) projects(m Member) ([]string, error) {
	rows, e := s.db.Query("SELECT name FROM projects ORDER BY name")
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	out := []string{}
	for rows.Next() {
		var name string
		if e = rows.Scan(&name); e != nil {
			return nil, e
		}
		if m.allows(name) {
			out = append(out, name)
		}
	}
	return out, rows.Err()
}

// Project and kind constraints are applied before reading any payload.
func (s *Store) list(m Member, p, k, name string) ([]Event, error) {
	var rows *sql.Rows
	var e error
	switch {
	case p == "":
		if m.Role != "admin" {
			return nil, denied
		}
		rows, e = s.db.Query("SELECT id,created,actor,action,project,kind,name,'' FROM audit ORDER BY id DESC LIMIT 100")
	case !m.allows(p):
		return nil, denied
	case k == "" && name == "":
		rows, e = s.db.Query(`SELECT id,created,actor,'save',project,kind,name,payload FROM revisions WHERE id IN
 (SELECT max(id) FROM revisions WHERE project=? GROUP BY kind,name) ORDER BY id DESC`, p)
	default:
		rows, e = s.db.Query("SELECT id,created,actor,'save',project,kind,name,payload FROM revisions WHERE project=? AND kind=? AND name=? ORDER BY id DESC", p, k, name)
	}
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	out := []Event{}
	for rows.Next() {
		var v Event
		var data string
		if e = rows.Scan(&v.ID, &v.Created, &v.Actor, &v.Action, &v.Project, &v.Kind, &v.Name, &data); e != nil {
			return nil, e
		}
		if data != "" {
			v.Data = json.RawMessage(data)
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

func prune(tx *sql.Tx, cut int64) error {
	if _, e := tx.Exec("DELETE FROM audit WHERE created<?", cut); e != nil {
		return e
	}
	// The current version is retained until an explicit delete.
	_, e := tx.Exec("DELETE FROM revisions WHERE created<? AND id NOT IN (SELECT max(id) FROM revisions GROUP BY project,kind,name)", cut)
	return e
}

func (s *Store) expire(days int) error {
	tx, e := s.db.Begin()
	if e != nil {
		return e
	}
	defer tx.Rollback()
	if e = prune(tx, time.Now().Unix()-int64(days)*86400); e != nil {
		return e
	}
	return tx.Commit()
}

func (s *Store) change(m Member, c Change) error {
	p, k, n := c.Project, c.Kind, c.Name
	if !identifier.MatchString(p) {
		return invalid
	}
	if !m.allows(p) || m.Role == "guest" {
		return denied
	}
	if c.Action == "create" || c.Action == "drop" {
		if m.Role != "admin" {
			return denied
		}
		if k != "" || n != "" {
			return invalid
		}
	} else {
		if (c.Action != "save" && c.Action != "delete") || !identifier.MatchString(n) || (k != "plan" && k != "policy" && k != "profile") {
			return invalid
		}
		if k == "policy" && m.Role != "admin" {
			return denied
		}
	}
	tx, e := s.db.Begin()
	if e != nil {
		return e
	}
	defer tx.Rollback()
	now := time.Now().Unix()
	var result sql.Result
	switch c.Action {
	case "create":
		result, e = tx.Exec("INSERT OR IGNORE INTO projects SELECT ? WHERE (SELECT count(*) FROM projects)<256", p)
	case "drop":
		result, e = tx.Exec("DELETE FROM projects WHERE name=?", p)
	case "delete":
		result, e = tx.Exec("DELETE FROM revisions WHERE project=? AND kind=? AND name=?", p, k, n)
	case "save":
		if !json.Valid(c.Data) {
			return invalid
		}
		result, e = tx.Exec(`INSERT INTO revisions(project,kind,name,payload,actor,created)
 SELECT ?,?,?,?,?,? WHERE EXISTS(SELECT 1 FROM projects WHERE name=?)
 AND (EXISTS(SELECT 1 FROM revisions WHERE project=? AND kind=? AND name=?)
 OR (SELECT count(*) FROM (SELECT DISTINCT kind,name FROM revisions WHERE project=?))<128)`, p, k, n, string(c.Data), m.ID, now, p, p, k, n, p)
		if e == nil {
			_, e = tx.Exec(`DELETE FROM revisions WHERE id IN (SELECT id FROM revisions WHERE project=? AND kind=? AND name=? ORDER BY id DESC LIMIT -1 OFFSET 20)`, p, k, n)
		}
	}
	if e != nil {
		return e
	}
	if count, err := result.RowsAffected(); err != nil || count == 0 {
		return conflict
	}
	if _, e = tx.Exec("INSERT INTO audit(actor,action,project,kind,name,created) VALUES(?,?,?,?,?,?)", m.ID, c.Action, p, k, n, now); e != nil {
		return e
	}
	return tx.Commit()
}
