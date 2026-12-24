package main

import (
	"fmt"
	"io"
	"os"
	"time"
)

func terminalDevice(stream any) bool {
	f, ok := stream.(*os.File)
	if !ok {
		return false
	}
	info, err := f.Stat()
	return err == nil && info.Mode()&os.ModeCharDevice != 0
}

// startLoading returns a stop function that waits for the final write. The
// dashboard and its error path can then use the same terminal without races.
func startLoading(out io.Writer, animated bool) func() {
	stop, finished := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(finished)
		tick := time.NewTicker(180 * time.Millisecond)
		defer tick.Stop()
		frames := [...]string{"[o.o]  *...", "[o.o]  .*..", "[-.-]  ..*.", "[o.o]  ...*"}
		for i := 0; ; i++ {
			select {
			case <-stop:
				if i > 0 {
					fmt.Fprint(out, "\r\033[2K")
				}
				return
			case <-tick.C:
				fmt.Fprintf(out, "\r\033[96;1m%s\033[0m  Loading planner inputs", frames[i%len(frames)])
				if !animated || i == 23 {
					tick.Stop()
				}
			}
		}
	}()
	return func() {
		close(stop)
		<-finished
	}
}
