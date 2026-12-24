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
	"mwga/internal/logs"
	"mwga/internal/stats"
	"mwga/internal/web"
)

func serve(ctx context.Context, conn *sql.DB) error {
	ctx, stop := signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)
	defer stop()
	logger := logs.NewHandler(os.Stderr, slog.LevelInfo, map[string]string{"service.name": "mwga", "service.version": version})
	slog.SetDefault(slog.New(logger)) // the log package's output goes there too

	l := ledger.New(conn)
	s := web.New(l, auth.New(conn), budget.New(conn), stats.New(conn))
	s.DB = conn
	s.Dev = os.Getenv("MWGA_DEV") == "1"
	s.Version = version
	srv := &http.Server{
		Addr:              env("MWGA_ADDR", "127.0.0.1:8080"),
		Handler:           s.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
		MaxHeaderBytes:    64 << 10, // Go's default is 1 MB; mwga's requests carry a few cookies
		// The whole request, body included: room for a 64 MB Actual export over a slow
		// link, while a client that trickles bytes can't hold a connection for ever.
		// No WriteTimeout, since it would also cut off a long import while it runs.
		ReadTimeout: 5 * time.Minute,
		IdleTimeout: 2 * time.Minute,
		ErrorLog:    slog.NewLogLogger(logger, slog.LevelWarn),
	}

	// The job ends before serve returns, since the caller then closes the database.
	interest := make(chan struct{})
	go func() {
		defer close(interest)
		payInterest(ctx, l)
	}()
	defer func() {
		stop()
		<-interest
	}()

	errc := make(chan error, 1)
	go func() { errc <- srv.ListenAndServe() }()
	slog.Info("listening", "mwga.listen_address", srv.Addr, "mwga.dev", s.Dev)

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

// payInterest adds the interest that is due now, then every day at InterestHour in
// the server's time zone, until ctx ends. A run that fails is logged; the next one
// (or the button in Account Settings) adds whatever is still missing.
func payInterest(ctx context.Context, l *ledger.Ledger) {
	for {
		if err := l.PayInterest(ctx); err != nil && ctx.Err() == nil {
			slog.Error("adding interest failed", "exception.message", err)
		}
		next := time.NewTimer(time.Until(nextInterestRun(time.Now())))
		select {
		case <-ctx.Done():
			next.Stop()
			return
		case <-next.C:
		}
	}
}

// nextInterestRun is the first InterestHour after now. It comes from the calendar, not
// from adding 24 hours, so it stays at that hour when the clocks change.
func nextInterestRun(now time.Time) time.Time {
	at := time.Date(now.Year(), now.Month(), now.Day(), ledger.InterestHour, 0, 0, 0, now.Location())
	if !at.After(now) {
		at = time.Date(now.Year(), now.Month(), now.Day()+1, ledger.InterestHour, 0, 0, 0, now.Location())
	}
	return at
}
