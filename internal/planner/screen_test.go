package planner

import (
	"fmt"
	"strings"
	"testing"
)

func TestScreenKeysAndSize(t *testing.T) {
	s, err := New("")
	if err != nil {
		t.Fatal(err)
	}
	u, err := newScreen(s)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(u.frame(82, 24, false), "33.46 / 80.00 GiB") {
		t.Fatal("wrong initial estimate")
	}
	for _, k := range []string{"p", ":", "r", "e", "q", "u", "e", "s", "t", "s", " ", "8", "0", "\r"} {
		u.key(k)
	}
	if u.passed() || u.a.Diff == nil {
		t.Fatal("expected pinned overflow")
	}
	u.key("f")
	if !u.passed() || u.now.Config.Concurrency != 62 {
		t.Fatal("fit")
	}
	for _, k := range []string{"/", "q", "w", "e", "n", "\r"} {
		u.key(k)
	}
	if u.now.Model != 1 {
		t.Fatal("model search")
	}
	for page := 0; page < 6; page++ {
		u.key(fmt.Sprint(page + 1))
		for _, w := range []int{19, 32, 45, 80, 160} {
			for _, h := range []int{5, 10, 16, 30} {
				frame := u.frame(w, h, false)
				if strings.Contains(frame, "\x1b") || strings.Count(frame, "\n") >= h {
					t.Fatal("plain or height")
				}
				for _, l := range strings.Split(frame, "\r\n") {
					if len(l) >= w {
						t.Fatal(l)
					}
				}
			}
		}
	}
	if !strings.Contains(u.frame(80, 24, true), "\x1b[") {
		t.Fatal("no color")
	}
	u.key("1")
	if !strings.Contains(u.frame(19, 5, false), "q:quit") {
		t.Fatal("hidden quit hint")
	}
	u.key(":")
	u.query = strings.Repeat("a", 48) + "end"
	small := u.frame(32, 10, false)
	if !strings.Contains(small, "end_") || !strings.Contains(small, "Esc Cancel") {
		t.Fatal(small)
	}
	u.key("esc")
	if !u.key("q") {
		t.Fatal("quit")
	}
}
