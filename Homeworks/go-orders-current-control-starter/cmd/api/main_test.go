package main

import (
	"context"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestRunMissingDatabaseURL(t *testing.T) {
	t.Setenv("DATABASE_URL", "")
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))

	err := run(context.Background(), logger)

	require.EqualError(t, err, "DATABASE_URL is required")
}

func TestRunInvalidDatabaseURL(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://%")
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))

	err := run(context.Background(), logger)

	require.ErrorContains(t, err, "failed to connect to PostgreSQL")
}

func TestRunPortInUse(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL is not set")
	}

	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	defer listener.Close()

	t.Setenv("DATABASE_URL", dsn)
	t.Setenv("HTTP_ADDR", listener.Addr().String())
	t.Setenv("JWT_SECRET", strings.Repeat("x", 32))
	t.Setenv("AUTH_READER_PASSWORD", "test-reader-password")
	t.Setenv("AUTH_WRITER_PASSWORD", "test-writer-password")
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))

	err = run(context.Background(), logger)

	require.ErrorIs(t, err, syscall.EADDRINUSE)
}

func TestEnvOrDefault(t *testing.T) {
	t.Setenv("HTTP_ADDR", "")
	require.Equal(t, ":8080", envOrDefault("HTTP_ADDR", ":8080"))

	t.Setenv("HTTP_ADDR", ":8081")
	require.Equal(t, ":8081", envOrDefault("HTTP_ADDR", ":8080"))
}

func TestRunHTTPServerGracefulShutdown(t *testing.T) {
	ctx, stop := context.WithCancel(context.Background())
	defer stop()

	addresses := make(chan string, 1)
	shutdownStarted := make(chan struct{})
	server := &http.Server{
		Addr: "127.0.0.1:0",
		BaseContext: func(listener net.Listener) context.Context {
			addresses <- listener.Addr().String()
			return context.Background()
		},
		Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			stop()
			select {
			case <-shutdownStarted:
				_, _ = w.Write([]byte("request completed"))
			case <-r.Context().Done():
			}
		}),
	}
	defer server.Close()
	server.RegisterOnShutdown(func() {
		close(shutdownStarted)
	})

	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	done := make(chan error, 1)
	go func() {
		done <- runHTTPServer(ctx, server, logger)
	}()

	var address string
	select {
	case address = <-addresses:
	case err := <-done:
		t.Fatalf("server stopped before accepting requests: %v", err)
	case <-time.After(5 * time.Second):
		t.Fatal("server did not start")
	}

	client := &http.Client{Timeout: 5 * time.Second}
	response, err := client.Get("http://" + address)
	require.NoError(t, err)
	defer response.Body.Close()

	body, err := io.ReadAll(response.Body)
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, response.StatusCode)
	require.Equal(t, "request completed", string(body))

	select {
	case err := <-done:
		require.NoError(t, err)
	case <-time.After(5 * time.Second):
		t.Fatal("server did not shut down")
	}
}
