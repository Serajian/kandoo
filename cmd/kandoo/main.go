// Command kandoo connects the agent of a folder with the running Kandoo app.
package main

import (
	"context"
	"os"
	"os/signal"
	"syscall"

	"github.com/Serajian/kandoo/cli"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	os.Exit(cli.Main(ctx))
}
