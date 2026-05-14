package ui

import (
	"fmt"
	"io"

	"github.com/charmbracelet/lipgloss"
)

// asciiLogo matches the comment-block ASCII art at the top of v2/index.ts.
const asciiLogo = `                     ___
   ___  _______  ___/ (_)__ _
  / _ \/ __/ _ \/ _  / / _ ` + "`" + `/
 / .__/_/  \___/\_,_/_/\_,_/
/_/`

// Banner returns the styled banner used at the top of help and on startup of
// interactive commands. Width is the terminal width; the banner soft-fits.
func Banner(width int) string {
	logo := lipgloss.NewStyle().
		Foreground(ColorPrimary).
		Bold(true).
		Render(asciiLogo)

	tagline := Subtitle.Render("the official cli for prodia's image-gen api")

	header := lipgloss.JoinVertical(lipgloss.Left, logo, "", tagline)

	if width <= 0 {
		return header
	}
	return lipgloss.NewStyle().MaxWidth(width).Render(header)
}

// PrintBanner writes the banner to w, no-op on non-TTYs to keep pipes clean.
func PrintBanner(w io.Writer) {
	if !IsTTY() {
		return
	}
	fmt.Fprintln(w, Banner(lipgloss.Width(asciiLogo)+20))
	fmt.Fprintln(w)
}
