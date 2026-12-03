package ui

import (
	"fmt"
	"io"
	"sync"
	"time"
)

// StartSpinner animates only on an interactive terminal and returns a stop function.
func StartSpinner(w io.Writer, message string) func() {
	if !Enabled(w) {
		return func() {}
	}
	stop := make(chan struct{})
	done := make(chan struct{})
	var once sync.Once
	go func() {
		defer close(done)
		frames := []string{"⠋", "⠙", "⠹", "⠸", "⠼", "⠴", "⠦", "⠧", "⠇", "⠏"}
		ticker := time.NewTicker(90 * time.Millisecond)
		defer ticker.Stop()
		for i := 0; ; i++ {
			select {
			case <-stop:
				fmt.Fprint(w, "\r\x1b[2K")
				return
			case <-ticker.C:
				fmt.Fprintf(w, "\r%s %s", paint(w, cyan, frames[i%len(frames)]), message)
			}
		}
	}()
	return func() {
		once.Do(func() {
			close(stop)
			<-done
		})
	}
}
