//go:build teams

package team

import (
	"path/filepath"
	"testing"
)

func testStore(t *testing.T) *Store {
	t.Helper()
	s, e := Open(filepath.Join(t.TempDir(), "team.db"))
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { s.Close() })
	return s
}
func TestSchema(t *testing.T) {
	s := testStore(t)
	if _, e := s.db.Exec("INSERT INTO projects VALUES ('alpha')"); e != nil {
		t.Fatal(e)
	}
	for _, target := range []int{2, 1, 2} {
		if e := s.migrate(target, false); e != nil {
			t.Fatal(e)
		}
		var v, n int
		if e := s.db.QueryRow("PRAGMA user_version").Scan(&v); e != nil || v != target {
			t.Fatal(e, v)
		}
		if e := s.db.QueryRow("SELECT count(*) FROM projects WHERE name='alpha'").Scan(&n); e != nil || n != 1 {
			t.Fatal(e, n)
		}
	}
	if _, e := s.db.Exec("PRAGMA user_version=99"); e != nil {
		t.Fatal(e)
	}
	if s.migrate(2, true) == nil {
		t.Fatal("accepted future version")
	}
	if _, e := Open("bad.db?mode=memory"); e == nil {
		t.Fatal("allowed query")
	}
}
func TestRejectUnknown(t *testing.T) {
	path := filepath.Join(t.TempDir(), "foreign.db")
	s, err := connect(path, true)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.db.Exec("CREATE TABLE something(x)"); err != nil {
		t.Fatal(err)
	}
	s.Close()
	if _, err = Open(path); err == nil {
		t.Fatal("accepted unrelated database")
	}
}
