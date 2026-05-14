package cmd

import (
	"context"
	"fmt"
	"os"

	"github.com/urfave/cli/v3"

	"github.com/alexisbchz/prodia-cli/internal/config"
	"github.com/alexisbchz/prodia-cli/internal/ui"
)

func configCommand() *cli.Command {
	return &cli.Command{
		Name:  "config",
		Usage: "view or modify the local CLI configuration",
		Commands: []*cli.Command{
			{
				Name:   "path",
				Usage:  "print the path to the config file",
				Action: runConfigPath,
			},
			{
				Name:   "show",
				Usage:  "print the resolved config (token is masked)",
				Action: runConfigShow,
			},
			{
				Name:   "set-base-url",
				Usage:  "override the API base URL (advanced)",
				Action: runConfigSetBaseURL,
			},
		},
	}
}

func runConfigPath(ctx context.Context, cmd *cli.Command) error {
	p, err := config.Path()
	if err != nil {
		return err
	}
	fmt.Println(p)
	return nil
}

func runConfigShow(ctx context.Context, cmd *cli.Command) error {
	r, err := config.Resolve()
	if err != nil {
		return err
	}
	fmt.Println(ui.KV("config", r.ConfigPath))
	if r.HasToken {
		fmt.Println(ui.KV("token", config.MaskToken(r.Token)+"  "+ui.Muted.Render("(from "+r.TokenFrom+")")))
	} else {
		fmt.Println(ui.KV("token", ui.Warn.Render("not set")))
	}
	base := r.BaseURL
	if base == "" {
		base = ui.Muted.Render("(default)")
	}
	fmt.Println(ui.KV("base url", base))
	return nil
}

func runConfigSetBaseURL(ctx context.Context, cmd *cli.Command) error {
	args := cmd.Args().Slice()
	if len(args) != 1 {
		return fmt.Errorf("usage: prodia config set-base-url <url> (pass an empty string to clear)")
	}
	c, err := config.Load()
	if err != nil {
		return err
	}
	c.BaseURL = args[0]
	if err := config.Save(c); err != nil {
		return err
	}
	if args[0] == "" {
		ui.Successf(os.Stdout, "cleared base URL override")
	} else {
		ui.Successf(os.Stdout, "base URL set to %s", ui.Code.Render(args[0]))
	}
	return nil
}
