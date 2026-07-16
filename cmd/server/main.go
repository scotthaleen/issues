// issue-server is the daemon for the issue tracker.
package main

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"time"

	"github.com/scotthaleen/issues/internal/config"
	"github.com/scotthaleen/issues/internal/server"
	"github.com/scotthaleen/issues/internal/store"
	"github.com/scotthaleen/issues/internal/versioninfo"

	"github.com/scotthaleen/go-app"
	"github.com/scotthaleen/go-toolbelt/httpserver"
	toolbeltlogging "github.com/scotthaleen/go-toolbelt/logging"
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
	logger, err := toolbeltlogging.Setup(toolbeltlogging.Config{
		Verbosity: verbosity,
		Output:    os.Stderr,
		Format:    toolbeltlogging.FormatAuto,
	})
	if err != nil {
		return fmt.Errorf("setting up logging: %w", err)
	}

	cfg, err := config.LoadServer()
	if err != nil {
		return fmt.Errorf("loading config: %w", err)
	}

	a, _, err := newServerApp(cfg, logger)
	if err != nil {
		return err
	}
	return a.Run()
}

func newServerApp(
	cfg *config.ServerConfig,
	logger *slog.Logger,
	httpOptions ...httpserver.Option,
) (*app.App, *httpserver.Server, error) {
	database, err := store.NewDatabase(cfg.DB)
	if err != nil {
		return nil, nil, fmt.Errorf("configuring database: %w", err)
	}
	st := store.New()
	handler := server.NewRouter(st, server.Config{Token: cfg.Token})
	httpOptions = append(httpOptions, httpserver.WithLogger(logger))
	srv := httpserver.New(httpserver.Config{
		Addr:              fmt.Sprintf(":%d", cfg.Port),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      60 * time.Second,
		IdleTimeout:       120 * time.Second,
	}, handler, httpOptions...)

	a := app.New(
		context.Background(),
		app.WithLogger(logger),
		app.WithStartTimeout(60*time.Second),
		app.WithStopTimeout(30*time.Second),
		app.WithSequentialStartup(
			app.Registered(database),
			app.Registered(st),
			app.Managed(srv),
		),
	)
	return a, srv, nil
}
