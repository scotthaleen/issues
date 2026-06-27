// issue-server is the daemon for the issue tracker.
package main

import (
	"context"
	"fmt"
	"github.com/scotthaleen/issues/internal/app"
	"github.com/scotthaleen/issues/internal/config"
	"github.com/scotthaleen/issues/internal/logging"
	"github.com/scotthaleen/issues/internal/server"
	"github.com/scotthaleen/issues/internal/store"
	"github.com/scotthaleen/issues/internal/versioninfo"
	"os"
	"os/signal"
	"syscall"

	"github.com/spf13/cobra"
)

var verbosity int

func main() {
	rootCmd := &cobra.Command{
		Use:   "issue-server",
		Short: "Issue tracker server",
	}

	startCmd := &cobra.Command{
		Use:   "start",
		Short: "Start the issue tracker server",
		RunE:  runStart,
	}

	startCmd.Flags().IntVarP(&verbosity, "verbose", "v", 1, "verbosity (0=warn, 1=info, 2=debug)")

	rootCmd.AddCommand(startCmd)
	rootCmd.AddCommand(systemdCmd())

	rootCmd.AddCommand(&cobra.Command{
		Use:   "version",
		Short: "Print version info",
		Run: func(_ *cobra.Command, _ []string) {
			fmt.Println(versioninfo.String())
		},
	})

	if err := rootCmd.Execute(); err != nil {
		os.Exit(1)
	}
}

func runStart(_ *cobra.Command, _ []string) error {
	logging.Setup(verbosity)

	cfg, err := config.LoadServer()
	if err != nil {
		return fmt.Errorf("loading config: %w", err)
	}

	ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer cancel()

	st := store.New()
	srv := server.New(server.Config{
		Port:  cfg.Port,
		Token: cfg.Token,
	})

	a := app.New(ctx,
		app.WithDependency(&store.Config{DBPath: cfg.DB}),
		app.WithRegisteredComponent[*store.Store](st),
		app.WithComponent(srv),
	)

	return a.Run()
}
