package main

import (
	"context"
	"dashboard/internal/config"
	"dashboard/internal/database"
	"dashboard/internal/httpapi"
	"dashboard/internal/testdb"
	"io"
	"net"
	"net/http"
	"os"
	"testing"
	"time"
)

func TestShutdown(t *testing.T) {
	checkServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(200) }))
}

func TestPostgresHealth(t *testing.T) {
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL unset")
	}
	c := config.Config{URL: url, Max: 2, DB: 3 * time.Second}
	pool, err := database.Open(t.Context(), c)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	testdb.Require(t, pool, false)
	checkServer(t, httpapi.Router(c, func(ctx context.Context) error { return database.Ready(ctx, pool) }))
}

func checkServer(t *testing.T, h http.Handler) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- serve(ctx, &http.Server{Handler: h}, l, config.Config{Shutdown: time.Second}) }()
	client := http.Client{Timeout: 4 * time.Second}
	resp, err := client.Get("http://" + l.Addr().String() + "/health")
	if err != nil {
		t.Fatal(err)
	}
	io.Copy(io.Discard, resp.Body)
	resp.Body.Close()
	if resp.StatusCode != 200 {
		t.Fatal(resp.Status)
	}
	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("shutdown timed out")
	}
}
