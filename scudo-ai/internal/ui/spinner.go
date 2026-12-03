package ui

import (
	"fmt"
	"io"
	"sync"
	"time"
)

// StartSpinner animates only on an interactive terminal and returns a stop function.
func StartSpinner(w io.Writer, message string) func() error {
	if !Enabled(w) {
		return func() error { return nil }
	}
	stop := make(chan struct{})
	done := make(chan error, 1)
	var once sync.Once
	go func() {
		var runErr error
		defer func() {
			done <- runErr
			close(done)
		}()
		frames := []string{"⠋", "⠙", "⠹", "⠸", "⠼", "⠴", "⠦", "⠧", "⠇", "⠏"}
		ticker := time.NewTicker(90 * time.Millisecond)
		defer ticker.Stop()
		for i := 0; ; i++ {
			select {
			case <-stop:
				if _, err := fmt.Fprint(w, "\r\x1b[2K"); err != nil {
					runErr = fmt.Errorf("clear spinner: %w", err)
				}
				return
			case <-ticker.C:
				if _, err := fmt.Fprintf(w, "\r%s %s", paint(w, cyan, frames[i%len(frames)]), message); err != nil {
					runErr = fmt.Errorf("write spinner: %w", err)
					return
				}
			}
		}
	}()
	return func() error {
		once.Do(func() {
			close(stop)
		})
		return <-done
	}
}
