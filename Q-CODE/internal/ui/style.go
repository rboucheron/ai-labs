package ui

import (
	"fmt"
	"io"
	"os"
	"strings"
	"sync"
	"time"
)

const (
	reset = "\x1b[0m"
	cyan = "\x1b[38;5;81m"
	purple = "\x1b[38;5;141m"
	green = "\x1b[38;5;114m"
	yellow = "\x1b[38;5;221m"
	red = "\x1b[38;5;203m"
	muted = "\x1b[38;5;245m"
	bold = "\x1b[1m"
)

// Enabled reports whether ANSI styling is appropriate for the destination.
func Enabled(w io.Writer) bool {
	if os.Getenv("NO_COLOR") != "" || os.Getenv("TERM") == "dumb" {
		return false
	}
	file, ok := w.(*os.File)
	if !ok || file == nil || file.Fd() != os.Stdout.Fd() {
		return false
	}
	info, err := file.Stat()
	return err == nil && info.Mode()&os.ModeCharDevice != 0
}

func paint(w io.Writer, code, value string) string {
	if !Enabled(w) {
		return value
	}
	return code + value + reset
}

func Accent(w io.Writer, value string) string  { return paint(w, cyan, value) }
func Muted(w io.Writer, value string) string   { return paint(w, muted, value) }
func Success(w io.Writer, value string) string { return paint(w, green, value) }
func Warning(w io.Writer, value string) string { return paint(w, yellow, value) }
func Error(w io.Writer, value string) string   { return paint(w, red, value) }
func Strong(w io.Writer, value string) string  { return paint(w, bold, value) }

func Banner(w io.Writer, version string) {
	logo := []string{
		"   ██████╗       ██████╗ ██████╗ ██████╗ ███████╗",
		"  ██╔═══██╗     ██╔════╝██╔═══██╗██╔══██╗██╔════╝",
		"  ██║   ██║     ██║     ██║   ██║██║  ██║█████╗  ",
		"  ██║▄▄ ██║     ██║     ██║   ██║██║  ██║██╔══╝  ",
		"  ╚██████╔╝     ╚██████╗╚██████╔╝██████╔╝███████╗",
		"   ╚══▀▀═╝       ╚═════╝ ╚═════╝ ╚═════╝ ╚══════╝",
	}
	for i, line := range logo {
		if Enabled(w) {
			color := cyan
			if i%2 == 1 {
				color = purple
			}
			fmt.Fprintln(w, color+line+reset)
		} else {
			fmt.Fprintln(w, line)
		}
	}
	fmt.Fprintf(w, "  %s  %s\n\n", Strong(w, "LOCAL AI • DEVELOPER TOOLKIT"), Muted(w, "v"+version))
}

func Section(w io.Writer, title string) {
	fmt.Fprintf(w, "\n%s\n", Strong(w, Accent(w, title)))
}

func Prompt(w io.Writer, label string) {
	fmt.Fprintf(w, "\n%s ", paint(w, cyan+bold, label))
}

func Progress(w io.Writer, status string, percent float64) {
	if percent < 0 { percent = 0 }
	if percent > 100 { percent = 100 }
	const width = 24
	filled := int(percent / 100 * width)
	bar := strings.Repeat("━", filled) + strings.Repeat("─", width-filled)
	fmt.Fprintf(w, "\r%s %s %5.1f%%", Muted(w, status), paint(w, cyan, bar), percent)
}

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
