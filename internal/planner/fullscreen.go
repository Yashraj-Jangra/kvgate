package planner

import (
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"golang.org/x/term"
)

// Fullscreen owns the terminal only for this interactive CLI invocation.
// Piped input or output and dumb terminals keep the line protocol.
func (s *Session) Fullscreen(input io.Reader, output io.Writer, color bool) (bool, error) {
	in, ok := input.(*os.File)
	out, okOut := output.(*os.File)
	if !ok || !okOut || os.Getenv("NO_COLOR") != "" || os.Getenv("TERM") == "dumb" || !term.IsTerminal(int(in.Fd())) || !term.IsTerminal(int(out.Fd())) {
		return s.Terminal(input, output, false)
	}
	u, err := newScreen(s)
	if err != nil {
		return false, err
	}
	fd := int(out.Fd())
	width, height, err := term.GetSize(fd)
	if err != nil {
		return s.Terminal(input, output, false)
	}
	signals := make(chan os.Signal, 1)
	signal.Notify(signals, os.Interrupt, syscall.SIGTERM)
	defer signal.Stop(signals)
	restore, err := enableConsole(out)
	if err != nil {
		return s.Terminal(input, output, false)
	}
	defer restore()
	old, err := term.MakeRaw(int(in.Fd()))
	if err != nil {
		return false, err
	}
	defer term.Restore(int(in.Fd()), old)
	defer io.WriteString(out, "\x1b[0m\x1b[?25h\x1b[?1049l")
	if _, err = io.WriteString(out, "\x1b[?1049h\x1b[?25l"); err != nil {
		return false, err
	}

	// One outstanding read at a time. Do not read ahead into the user's shell.
	keys := make(chan byte, 64)
	errors := make(chan error, 1)
	read := make(chan struct{}, 1)
	defer close(read)
	go func() {
		var buf [64]byte
		for range read {
			n, e := in.Read(buf[:])
			for _, b := range buf[:n] {
				keys <- b
			}
			if e != nil {
				errors <- e
				return
			}
		}
	}()
	tick := time.NewTicker(200 * time.Millisecond)
	defer tick.Stop()
	dirty := true
	escape := ""
	var timeout <-chan time.Time
	waiting := false
	for {
		if dirty {
			if _, err = io.WriteString(out, "\x1b[H\x1b[2J"+u.frame(width, height, color)); err != nil {
				return false, err
			}
			dirty = false
		}
		if !waiting && len(keys) == 0 {
			read <- struct{}{}
			waiting = true
		}
		var key string
		select {
		case <-signals:
			return u.passed(), nil
		case err := <-errors:
			if err == io.EOF {
				return u.passed(), nil
			}
			return false, err
		case <-tick.C:
			w, h, e := term.GetSize(fd)
			if e == nil && (w != width || h != height) {
				width, height, dirty = w, h, true
			}
			continue
		case <-timeout:
			key = "esc"
			escape = ""
			timeout = nil
		case b := <-keys:
			waiting = false
			if b == 27 {
				escape = "esc"
				timeout = time.After(100 * time.Millisecond)
				continue
			}
			if escape == "esc" && (b == '[' || b == 'O') {
				escape = "arrow"
				continue
			}
			if escape == "arrow" {
				key = map[byte]string{'A': "up", 'B': "down", 'C': "right", 'D': "left"}[b]
			} else {
				key = string(b)
			}
			escape = ""
			timeout = nil
		}
		if key == "e" && u.mode == "" {
			u.notice = u.export(".")
		} else if u.key(key) {
			return u.passed(), nil
		}
		dirty = true
	}
}

func (u *screen) export(dir string) string {
	zip, err := u.s.bundle(u.now, u.a)
	if err != nil {
		return err.Error()
	}
	f, err := os.OpenFile(filepath.Join(dir, "kvgate.zip"), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if os.IsExist(err) {
		return "kvgate.zip exists. Move it before exporting."
	}
	if err != nil {
		return err.Error()
	}
	_, err = f.Write(zip)
	closeErr := f.Close()
	if err == nil {
		err = closeErr
	}
	if err != nil {
		os.Remove(f.Name())
		return err.Error()
	}
	return fmt.Sprintf("Saved kvgate.zip (%d bytes)", len(zip))
}
