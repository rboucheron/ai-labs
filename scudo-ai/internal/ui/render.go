package ui

import (
	"fmt"
	"io"
	"strings"
)

func Banner(w io.Writer, version string) error {
	logo := []string{"  ██████╗", "  ██╔══██╗", "  ██████╔╝", "  ╚═════╝"}
	if _, err := fmt.Fprintf(w, "%s  %s\n", logo[0], Strong(w, "scudo-ai")); err != nil {
		return err
	}
	if _, err := fmt.Fprintf(w, "%s  %s\n", logo[1], Muted(w, "local ai toolkit · v"+version)); err != nil {
		return err
	}
	for _, line := range logo[2:] {
		if _, err := fmt.Fprintln(w, line); err != nil {
			return err
		}
	}
	if _, err := fmt.Fprintln(w); err != nil {
		return err
	}
	return nil
}

func Section(w io.Writer, title string) error {
	_, err := fmt.Fprintf(w, "\n%s\n", Strong(w, Accent(w, title)))
	return err
}

func Prompt(w io.Writer, label string) error {
	_, err := fmt.Fprintf(w, "\n%s ", paint(w, cyan+bold, label))
	return err
}

func Progress(w io.Writer, status string, percent float64) error {
	if percent < 0 {
		percent = 0
	}
	if percent > 100 {
		percent = 100
	}
	const width = 24
	filled := int(percent / 100 * width)
	bar := strings.Repeat("━", filled) + strings.Repeat("─", width-filled)
	_, err := fmt.Fprintf(w, "\r%s %s %5.1f%%", Muted(w, status), paint(w, cyan, bar), percent)
	return err
}
