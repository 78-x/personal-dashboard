package main

import (
	"context"
	"dashboard/internal/config"
	"dashboard/internal/database"
	"dashboard/internal/entertainment"
	"dashboard/internal/habits"
	"dashboard/internal/httpapi"
	"dashboard/internal/news"
	"dashboard/internal/profile"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"
)

func main() {
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stderr, nil)))
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx); err != nil {
		slog.Error("server failed", "error", err)
		os.Exit(1)
	}
}

func run(ctx context.Context) error {
	c, err := config.Load()
	if err != nil {
		return err
	}
	pool, err := database.Open(ctx, c)
	if err != nil {
		return err
	}
	defer pool.Close()
	feeds, err := news.New(ctx, pool, c)
	if err != nil {
		return err
	}
	handler := httpapi.Router(c, func(ctx context.Context) error { return database.Ready(ctx, pool) }, func(m *http.ServeMux) {
		profile.Register(m, pool, c, time.Now)
		habits.Register(m, pool, c, time.Now)
		entertainment.Register(m, pool, c, time.Now)
		feeds.Register(m)
	})
	srv := &http.Server{Handler: handler, ReadTimeout: c.Read, WriteTimeout: c.Write, IdleTimeout: c.Read * 6}
	l, err := net.Listen("tcp", c.Addr)
	if err != nil {
		return err
	}
	slog.Info("listening", "address", l.Addr().String())
	worker, stop := context.WithCancel(ctx)
	done := make(chan struct{})
	go func() { defer close(done); feeds.Run(worker) }()
	defer func() { stop(); <-done }()
	return serve(ctx, srv, l, c)
}

func serve(ctx context.Context, srv *http.Server, l net.Listener, c config.Config) error {
	done := make(chan error, 1)
	go func() { done <- srv.Serve(l) }()
	select {
	case err := <-done:
		return err
	case <-ctx.Done():
		slog.Info("shutting down")
		shutdown, cancel := context.WithTimeout(context.Background(), c.Shutdown)
		defer cancel()
		if err := srv.Shutdown(shutdown); err != nil {
			srv.Close()
			return err
		}
		if err := <-done; !errors.Is(err, http.ErrServerClosed) {
			return err
		}
		return nil
	}
}
