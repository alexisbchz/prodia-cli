package cmd

import (
	"context"
	"encoding/json"
	"fmt"
	"os"

	"github.com/charmbracelet/lipgloss"
	"github.com/urfave/cli/v3"

	"github.com/prodialabs/prodia-cli/internal/prodia"
	"github.com/prodialabs/prodia-cli/internal/ui"
)

func typesCommand() *cli.Command {
	return &cli.Command{
		Name:    "types",
		Aliases: []string{"models"},
		Usage:   "list curated Prodia job types",
		Flags: []cli.Flag{
			&cli.BoolFlag{Name: "json", Usage: "emit machine-readable JSON"},
		},
		Action: runTypes,
	}
}

func runTypes(ctx context.Context, cmd *cli.Command) error {
	if cmd.Bool("json") {
		return json.NewEncoder(os.Stdout).Encode(prodia.KnownJobTypes)
	}

	currentFamily := ""
	for _, t := range prodia.KnownJobTypes {
		if t.Family != currentFamily {
			fmt.Println()
			fmt.Println(ui.Tag.Render(t.Family))
			currentFamily = t.Family
		}
		line := lipgloss.JoinHorizontal(
			lipgloss.Top,
			ui.Strong.Render(t.Label),
			"  ",
			ui.Muted.Render("("+t.Type+")"),
		)
		fmt.Println("  " + line)
		fmt.Println("    " + ui.Muted.Render(t.Description))
	}
	fmt.Println()
	ui.Infof(os.Stdout, "the API accepts any valid type — pass an arbitrary one with %s", ui.Code.Render("--type"))
	return nil
}
