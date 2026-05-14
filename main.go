// Command prodia is a friendly terminal front-end for Prodia's v2 inference
// API. See `prodia --help` and the README for usage.
package main

import (
	"context"
	"os"
	"os/signal"
	"syscall"

	"github.com/alexisbchz/prodia-cli/cmd"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if err := cmd.New().Run(ctx, os.Args); err != nil {
		// urfave/cli already writes the error to stderr in most cases. Exit
		// with a non-zero code so shell pipelines can branch on success.
		os.Exit(1)
	}
}
