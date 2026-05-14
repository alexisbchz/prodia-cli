package cmd

import (
	"context"
	"fmt"
	"os"

	"github.com/charmbracelet/huh"
	"github.com/urfave/cli/v3"

	"github.com/prodialabs/prodia-cli/internal/config"
	"github.com/prodialabs/prodia-cli/internal/ui"
)

func authCommand() *cli.Command {
	return &cli.Command{
		Name:  "auth",
		Usage: "manage your Prodia API token",
		Commands: []*cli.Command{
			{
				Name:  "login",
				Usage: "save your Prodia API token (interactive)",
				Flags: []cli.Flag{
					&cli.StringFlag{
						Name:  "token",
						Usage: "set the token non-interactively (avoid in shell history — prefer the prompt)",
					},
				},
				Action: runAuthLogin,
			},
			{
				Name:   "logout",
				Usage:  "delete your saved Prodia API token",
				Action: runAuthLogout,
			},
			{
				Name:   "whoami",
				Usage:  "show the token currently in use (masked)",
				Action: runAuthWhoami,
			},
		},
	}
}

func runAuthLogin(ctx context.Context, cmd *cli.Command) error {
	ui.PrintBanner(os.Stdout)

	token := cmd.String("token")

	if token == "" {
		err := huh.NewForm(
			huh.NewGroup(
				huh.NewNote().
					Title(ui.Title.Render("Sign in to Prodia")).
					Description("Grab a v2 token from " + ui.Accent.Render("https://app.prodia.com/api") + "\nIt'll be stored at " + configPathHint()),
				huh.NewInput().
					Title("API token").
					Prompt("› ").
					EchoMode(huh.EchoModePassword).
					Placeholder("paste your prodia v2 token here").
					Validate(func(s string) error {
						if len(s) < 8 {
							return fmt.Errorf("that doesn't look like a token (too short)")
						}
						return nil
					}).
					Value(&token),
			),
		).Run()
		if err != nil {
			return err
		}
	}

	c, err := config.Load()
	if err != nil {
		return err
	}
	c.Token = token
	if err := config.Save(c); err != nil {
		return err
	}

	p, _ := config.Path()
	ui.Successf(os.Stdout, "saved token to %s", p)
	ui.Infof(os.Stdout, "try %s next", ui.Code.Render("prodia generate"))
	return nil
}

func runAuthLogout(ctx context.Context, cmd *cli.Command) error {
	if err := config.Clear(); err != nil {
		return err
	}
	ui.Successf(os.Stdout, "removed saved token")
	return nil
}

func runAuthWhoami(ctx context.Context, cmd *cli.Command) error {
	r, err := config.Resolve()
	if err != nil {
		return err
	}
	if !r.HasToken {
		ui.Warnf(os.Stdout, "no token set — run %s", ui.Code.Render("prodia auth login"))
		return nil
	}
	fmt.Println(ui.KV("token", config.MaskToken(r.Token)))
	fmt.Println(ui.KV("source", r.TokenFrom))
	if r.BaseURL != "" {
		fmt.Println(ui.KV("base url", r.BaseURL))
	}
	if r.TokenFrom == "file" {
		fmt.Println(ui.KV("config", r.ConfigPath))
	}
	return nil
}

func configPathHint() string {
	p, err := config.Path()
	if err != nil {
		return "your config directory"
	}
	return ui.Code.Render(p)
}
