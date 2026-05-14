// Package ui owns the visual identity of the CLI: a small set of named
// lipgloss styles, a banner, and helpers for rendering success/error/info
// blocks. All output flows through here so the look stays consistent.
package ui

import (
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/charmbracelet/lipgloss"
)

// Prodia brand-ish palette. Deliberately kept tiny.
var (
	ColorPrimary = lipgloss.Color("#7C5CFF") // violet
	ColorAccent  = lipgloss.Color("#22D3EE") // cyan
	ColorOk      = lipgloss.Color("#22C55E")
	ColorWarn    = lipgloss.Color("#F59E0B")
	ColorErr     = lipgloss.Color("#EF4444")
	ColorMuted   = lipgloss.Color("#7280A8")
	ColorFg      = lipgloss.Color("#E5E7EB")
)

var (
	Title = lipgloss.NewStyle().
		Foreground(ColorPrimary).
		Bold(true)

	Subtitle = lipgloss.NewStyle().
			Foreground(ColorMuted).
			Italic(true)

	Tag = lipgloss.NewStyle().
		Foreground(lipgloss.Color("#0B1020")).
		Background(ColorPrimary).
		Padding(0, 1).
		Bold(true)

	Accent = lipgloss.NewStyle().Foreground(ColorAccent).Bold(true)
	OK     = lipgloss.NewStyle().Foreground(ColorOk).Bold(true)
	Warn   = lipgloss.NewStyle().Foreground(ColorWarn).Bold(true)
	Err    = lipgloss.NewStyle().Foreground(ColorErr).Bold(true)
	Muted  = lipgloss.NewStyle().Foreground(ColorMuted)
	Strong = lipgloss.NewStyle().Foreground(ColorFg).Bold(true)
	Code   = lipgloss.NewStyle().
		Foreground(ColorAccent).
		Background(lipgloss.Color("#111827")).
		Padding(0, 1)

	Panel = lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(ColorPrimary).
		Padding(1, 2)
)

// Successf renders a green check-mark line.
func Successf(w io.Writer, format string, a ...any) {
	fmt.Fprintln(w, OK.Render("✓")+" "+fmt.Sprintf(format, a...))
}

// Infof renders a cyan info line.
func Infof(w io.Writer, format string, a ...any) {
	fmt.Fprintln(w, Accent.Render("›")+" "+fmt.Sprintf(format, a...))
}

// Warnf renders a yellow warning line.
func Warnf(w io.Writer, format string, a ...any) {
	fmt.Fprintln(w, Warn.Render("!")+" "+fmt.Sprintf(format, a...))
}

// Errorf renders a red error line.
func Errorf(w io.Writer, format string, a ...any) {
	fmt.Fprintln(w, Err.Render("✗")+" "+fmt.Sprintf(format, a...))
}

// KV renders an aligned key/value pair.
func KV(key, value string) string {
	return Muted.Render(padRight(key, 12)) + " " + value
}

func padRight(s string, n int) string {
	if len(s) >= n {
		return s
	}
	return s + strings.Repeat(" ", n-len(s))
}

// IsTTY reports whether stdout is attached to an interactive terminal.
// Used to decide whether to draw banners/forms or fall back to plain output.
func IsTTY() bool {
	fi, err := os.Stdout.Stat()
	if err != nil {
		return false
	}
	return (fi.Mode() & os.ModeCharDevice) != 0
}
