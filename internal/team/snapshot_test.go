//go:build teams

package team

import (
	"os"
	"path/filepath"
	"testing"
)

func TestRecovery(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "source.db")
	backup := filepath.Join(dir, "it's a copy.db")
	dst := filepath.Join(dir, "clean.db")
	s, e := Open(src)
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	if _, e = s.db.Exec("INSERT INTO projects VALUES('first')"); e != nil {
		t.Fatal(e)
	}
	if e = Snapshot(src, backup); e != nil {
		t.Fatal(e)
	}
	if _, e = s.db.Exec("DELETE FROM projects"); e != nil {
		t.Fatal(e)
	}
	if Snapshot(src, backup) == nil || Snapshot(backup, src) == nil {
		t.Fatal("overwrite")
	}
	if e = Snapshot(backup, dst); e != nil {
		t.Fatal(e)
	}
	if e = Migrate(dst, 1); e != nil {
		t.Fatal(e)
	}
	restored, e := Open(dst)
	if e != nil {
		t.Fatal(e)
	}
	defer restored.Close()
	var project string
	if e = restored.db.QueryRow("SELECT name FROM projects").Scan(&project); e != nil || project != "first" {
		t.Fatal(e, project)
	}
	bad := filepath.Join(dir, "invalid.db")
	if e = os.WriteFile(bad, []byte("truncated"), 0600); e != nil {
		t.Fatal(e)
	}
	if Snapshot(bad, bad+".copy") == nil {
		t.Fatal("invalid snapshot")
	}
	if _, e = os.Stat(bad + ".copy"); !os.IsNotExist(e) {
		t.Fatal("unexpected copy")
	}
}
