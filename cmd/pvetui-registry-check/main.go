// Command pvetui-registry-check validates registry submissions and their ZIPs.
package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"

	"github.com/devnullvoid/pvetui/internal/extensions"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	if err := run(ctx, os.Args[1:], os.Stdout); err != nil {
		_, _ = fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(ctx context.Context, args []string, out io.Writer) error {
	flags := flag.NewFlagSet("pvetui-registry-check", flag.ContinueOnError)
	assets := flags.String("assets", "", "Read archives from this directory instead of downloading from GitHub")
	if err := flags.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return nil
		}
		return err
	}
	if flags.NArg() != 1 {
		return fmt.Errorf("usage: pvetui-registry-check [-assets DIRECTORY] index.json")
	}
	index, err := os.Open(flags.Arg(0)) // #nosec G304 -- the reviewer supplies the index path.
	if err != nil {
		return fmt.Errorf("open registry index: %w", err)
	}
	defer func() { _ = index.Close() }()
	count, err := extensions.CheckRegistry(ctx, index, *assets)
	if err != nil {
		return err
	}
	_, err = fmt.Fprintf(out, "Verified %d plugin release archives.\n", count)
	return err
}
