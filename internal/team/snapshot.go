//go:build teams

package team

import (
	"errors"
	"os"
)

// Snapshot implements backup and restore. Both require a new destination.
// VACUUM INTO reads a consistent SQLite snapshot even with an active writer.
func Snapshot(src, dst string) error {
	path, err := pathForDB(dst)
	if err != nil {
		return err
	}
	s, err := connect(src, false)
	if err != nil {
		return err
	}
	defer s.Close()
	if err = s.check(); err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	done := false
	defer func() {
		if !done {
			os.Remove(path)
		}
	}()
	if err = f.Close(); err != nil {
		return err
	}
	if _, err = s.db.Exec("VACUUM INTO ?", path); err != nil {
		return err
	}
	copyDB, err := connect(path, false)
	if err != nil {
		return err
	}
	defer copyDB.Close()
	if err = copyDB.check(); err != nil {
		return err
	}
	done = true
	return nil
}

func (s *Store) check() error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err = version(tx, false); err != nil {
		return err
	}
	var result string
	if err = tx.QueryRow("PRAGMA integrity_check").Scan(&result); err != nil || result != "ok" {
		return errors.New("database integrity check failed")
	}
	var n int
	if err = tx.QueryRow("SELECT count(*) FROM pragma_foreign_key_check").Scan(&n); err != nil || n != 0 {
		return errors.New("database reference check failed")
	}
	return nil
}

func Migrate(path string, target int) error {
	s, err := connect(path, false)
	if err != nil {
		return err
	}
	defer s.Close()
	if err = s.check(); err != nil {
		return err
	}
	return s.migrate(target, false)
}
