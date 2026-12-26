//go:build teams

// Package team implements the optional single-instance project store.
package team

import (
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	_ "modernc.org/sqlite"
)

const current = 2
const appID = 1263945556
const schema = `
CREATE TABLE projects(name TEXT PRIMARY KEY NOT NULL);
CREATE TABLE revisions(
 id INTEGER PRIMARY KEY AUTOINCREMENT, project TEXT NOT NULL REFERENCES projects(name) ON DELETE CASCADE,
 kind TEXT NOT NULL, name TEXT NOT NULL, payload TEXT NOT NULL, actor TEXT NOT NULL, created INTEGER NOT NULL);
CREATE TABLE audit(
 id INTEGER PRIMARY KEY AUTOINCREMENT, actor TEXT NOT NULL, action TEXT NOT NULL, project TEXT NOT NULL,
 kind TEXT NOT NULL, name TEXT NOT NULL, created INTEGER NOT NULL);
PRAGMA application_id=1263945556;
PRAGMA user_version=1;`

type Store struct{ db *sql.DB }

func (s *Store) Close() error { return s.db.Close() }

// Reject SQLite URI parameters and special in-memory names. Single connection
// keeps PRAGMA state consistent and serializes writes on every platform.
func pathForDB(path string) (string, error) {
	if path == "" || strings.ContainsAny(path, "?#\x00") || path == ":memory:" || strings.HasPrefix(path, "file:") {
		return "", errors.New("expected a local database path")
	}
	return filepath.Abs(path)
}

func connect(path string, create bool) (*Store, error) {
	path, err := pathForDB(path)
	if err != nil {
		return nil, err
	}
	if create {
		f, err := os.OpenFile(path, os.O_RDWR|os.O_CREATE, 0600)
		if err != nil {
			return nil, err
		}
		if err = f.Close(); err != nil {
			return nil, err
		}
	}
	info, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, errors.New("expected a database file")
	}
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	if _, err = db.Exec("PRAGMA busy_timeout=3000; PRAGMA foreign_keys=ON; PRAGMA secure_delete=ON; PRAGMA temp_store=MEMORY; PRAGMA trusted_schema=OFF"); err != nil {
		db.Close()
		return nil, err
	}
	return &Store{db}, nil
}

func Open(path string) (*Store, error) {
	s, err := connect(path, true)
	if err != nil {
		return nil, err
	}
	if err = s.migrate(current, true); err != nil {
		s.Close()
		return nil, err
	}
	return s, nil
}

func version(tx *sql.Tx, emptyOK bool) (int, error) {
	var id, v, n int
	for _, q := range []struct {
		sql string
		out *int
	}{{"PRAGMA application_id", &id}, {"PRAGMA user_version", &v}, {"SELECT count(*) FROM sqlite_schema", &n}} {
		if err := tx.QueryRow(q.sql).Scan(q.out); err != nil {
			return 0, err
		}
	}
	if emptyOK && id == 0 && v == 0 && n == 0 {
		return 0, nil
	}
	if id != appID || v < 1 || v > current {
		return 0, fmt.Errorf("unrecognized or unsupported team database (schema %d)", v)
	}
	for _, q := range []string{"SELECT name FROM projects LIMIT 0", "SELECT id,project,kind,name,payload,actor,created FROM revisions LIMIT 0", "SELECT id,actor,action,project,kind,name,created FROM audit LIMIT 0"} {
		if _, err := tx.Exec(q); err != nil {
			return 0, err
		}
	}
	return v, nil
}

func (s *Store) migrate(target int, init bool) error {
	if target < 1 || target > current {
		return errors.New("invalid schema target")
	}
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	v, err := version(tx, init)
	if err != nil {
		return err
	}
	if v == 0 {
		if _, err = tx.Exec(schema); err != nil {
			return err
		}
		v = 1
	}
	// Schema 2 accelerates history and retention without changing the v1 rows.
	switch {
	case v == 1 && target == 2:
		_, err = tx.Exec(`CREATE INDEX item_versions ON revisions(project,kind,name,id);
 CREATE INDEX audit_age ON audit(created);
 PRAGMA user_version=2;`)
	case v == 2 && target == 1:
		_, err = tx.Exec("DROP INDEX item_versions; DROP INDEX audit_age; PRAGMA user_version=1;")
	}
	if err != nil {
		return err
	}
	return tx.Commit()
}
