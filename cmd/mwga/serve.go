package main

import (
	"context"
	"database/sql"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"mwga/internal/auth"
	"mwga/internal/budget"
	"mwga/internal/ledger"
	"mwga/internal/stats"
	"mwga/internal/web"
)

func serve(ctx context.Context, conn *sql.DB) error {
	ctx, stop := signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)
	defer stop()

	s := web.New(ledger.New(conn), auth.New(conn), budget.New(conn), stats.New(conn))
	s.DB = conn
	s.Dev = os.Getenv("MWGA_DEV") == "1"
	s.Version = version
	srv := &http.Server{
		Addr:              env("MWGA_ADDR", "127.0.0.1:8080"),
		Handler:           s.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
	}

	errc := make(chan error, 1)
	go func() { errc <- srv.ListenAndServe() }()
	slog.Info("listening", "addr", srv.Addr, "version", version, "dev", s.Dev)

	select {
	case err := <-errc:
		return err
	case <-ctx.Done():
	}
	shutdown, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdown); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}
