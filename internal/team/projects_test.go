//go:build teams

package team

import (
	"encoding/json"
	"testing"
)

func TestProjectLifecycle(t *testing.T) {
	s := testStore(t)
	admin := Member{ID: "a", Role: "admin"}
	editor := Member{ID: "e", Role: "editor", Projects: []string{"blue"}}
	guest := Member{ID: "g", Role: "guest", Projects: []string{"blue"}}
	for _, p := range []string{"blue", "red"} {
		if e := s.change(admin, Change{Action: "create", Project: p}); e != nil {
			t.Fatal(e)
		}
	}
	c := Change{"save", "blue", "plan", "one", json.RawMessage("{}")}
	if s.change(guest, c) != denied {
		t.Fatal("guest write")
	}
	c.Project = "red"
	if s.change(editor, c) != denied {
		t.Fatal("cross project write")
	}
	if _, e := s.list(editor, "red", "", ""); e != denied {
		t.Fatal("cross project read")
	}
	c.Project = "blue"
	for i := 0; i < 22; i++ {
		if e := s.change(editor, c); e != nil {
			t.Fatal(e)
		}
	}
	if a, e := s.projects(guest); e != nil || len(a) != 1 || a[0] != "blue" {
		t.Fatal(a, e)
	}
	if a, e := s.list(guest, "blue", "", ""); e != nil || len(a) != 1 {
		t.Fatal(a, e)
	}
	if a, e := s.list(guest, "blue", "plan", "one"); e != nil || len(a) != 20 {
		t.Fatal(len(a), e)
	}
	if a, e := s.list(admin, "", "", ""); e != nil || len(a) != 24 || a[0].Actor != "e" || a[0].Data != nil {
		t.Fatal(len(a), e)
	}
	if _, e := s.db.Exec("UPDATE revisions SET created=0; UPDATE audit SET created=0"); e != nil {
		t.Fatal(e)
	}
	if e := s.expire(7); e != nil {
		t.Fatal(e)
	}
	if a, e := s.list(guest, "blue", "plan", "one"); e != nil || len(a) != 1 {
		t.Fatal(a, e)
	}
	if a, e := s.list(admin, "", "", ""); e != nil || len(a) != 0 {
		t.Fatal(a, e)
	}
	if e := s.change(admin, Change{Action: "drop", Project: "blue"}); e != nil {
		t.Fatal(e)
	}
	if a, e := s.list(guest, "blue", "", ""); e != nil || len(a) > 0 {
		t.Fatal(a, e)
	}
}
