// Package cmd wires every subcommand under the root urfave/cli/v3 app.
package cmd

import (
	"context"

	"github.com/urfave/cli/v3"
)

// Version is set at build time via -ldflags "-X github.com/.../cmd.Version=…".
var Version = "dev"

// New constructs the top-level App.
func New() *cli.Command {
	app := &cli.Command{
		Name:    "prodia",
		Usage:   "generate images with Prodia's API, from your terminal",
		Version: Version,
		Suggest: true,
		Flags: []cli.Flag{
			&cli.BoolFlag{
				Name:    "no-banner",
				Usage:   "suppress the ASCII banner on interactive commands",
				Sources: cli.EnvVars("PRODIA_NO_BANNER"),
			},
		},
		Commands: []*cli.Command{
			generateCommand(),
			authCommand(),
			typesCommand(),
			configCommand(),
		},
		Action: func(ctx context.Context, cmd *cli.Command) error {
			// Default action: print help. urfave/cli already does this when
			// no subcommand and no Action is set, but we set it explicitly so
			// `prodia` prints the same help as `prodia --help`.
			return cli.ShowAppHelp(cmd)
		},
	}
	return app
}
