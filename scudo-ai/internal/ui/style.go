package ui

import (
	"io"
	"os"
)

const (
	reset  = "\x1b[0m"
	cyan   = "\x1b[38;5;81m"
	purple = "\x1b[38;5;141m"
	green  = "\x1b[38;5;114m"
	yellow = "\x1b[38;5;221m"
	red    = "\x1b[38;5;203m"
	muted  = "\x1b[38;5;245m"
	bold   = "\x1b[1m"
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
