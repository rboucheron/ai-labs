package ui

import (
	"fmt"
	"io"
	"strings"
)

func Banner(w io.Writer, version string) {
	logo := []string{"  ██████╗", "  ██╔══██╗", "  ██████╔╝", "  ╚═════╝"}
	fmt.Fprintf(w, "%s  %s\n", logo[0], Strong(w, "scudo-ai"))
	fmt.Fprintf(w, "%s  %s\n", logo[1], Muted(w, "local ai toolkit · v"+version))
	for _, line := range logo[2:] {
		fmt.Fprintln(w, line)
	}
	fmt.Fprintln(w)
}

func Section(w io.Writer, title string) {
	fmt.Fprintf(w, "\n%s\n", Strong(w, Accent(w, title)))
}

func Prompt(w io.Writer, label string) {
	fmt.Fprintf(w, "\n%s ", paint(w, cyan+bold, label))
}

func Progress(w io.Writer, status string, percent float64) {
	if percent < 0 {
		percent = 0
	}
	if percent > 100 {
		percent = 100
	}
	const width = 24
	filled := int(percent / 100 * width)
	bar := strings.Repeat("━", filled) + strings.Repeat("─", width-filled)
	fmt.Fprintf(w, "\r%s %s %5.1f%%", Muted(w, status), paint(w, cyan, bar), percent)
}
