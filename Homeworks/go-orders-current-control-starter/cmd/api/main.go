package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	_ "example.com/order-service/docs"
	"example.com/order-service/internal/auth"
	"example.com/order-service/internal/handler"
	"example.com/order-service/internal/pricing"
	"example.com/order-service/internal/repository/postgres"
	"example.com/order-service/internal/service"

	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/jmoiron/sqlx"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

// @title Orders API
// @version 1.0
// @description REST API for managing orders.
// @securityDefinitions.apikey BearerAuth
// @in header
// @name Authorization
// @description Enter Bearer followed by the access token.
func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	if err := run(context.Background(), logger); err != nil {
		logger.Error("service stopped", "error", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, logger *slog.Logger) error {
	databaseURL := os.Getenv("DATABASE_URL")
	if databaseURL == "" {
		return errors.New("DATABASE_URL is required")
	}

	pingCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
	db, err := sqlx.ConnectContext(pingCtx, "pgx", databaseURL)
	cancel()
	if err != nil {
		return fmt.Errorf("failed to connect to PostgreSQL: %w", err)
	}
	defer db.Close()

	db.SetMaxOpenConns(10)
	db.SetMaxIdleConns(5)
	db.SetConnMaxLifetime(30 * time.Minute)

	logger.Info("connected to PostgreSQL")

	authentication, err := auth.NewService(
		os.Getenv("JWT_SECRET"),
		os.Getenv("AUTH_READER_PASSWORD"),
		os.Getenv("AUTH_WRITER_PASSWORD"),
	)
	if err != nil {
		return fmt.Errorf("configure authentication: %w", err)
	}

	repository := postgres.NewOrderRepository(db)
	var calculator pricing.Calculator = pricing.LocalCalculator{}
	if pricingAddress := os.Getenv("PRICING_GRPC_ADDR"); pricingAddress != "" {
		connection, err := grpc.NewClient(pricingAddress, grpc.WithTransportCredentials(insecure.NewCredentials()))
		if err != nil {
			return fmt.Errorf("configure pricing client: %w", err)
		}
		defer connection.Close()
		calculator = pricing.NewGRPCCalculator(connection)
		logger.Info("using gRPC pricing", "address", pricingAddress)
	}
	orderService := service.NewOrderServiceWithCalculator(repository, calculator)
	router := handler.NewRouter(orderService, authentication, logger)

	address := envOrDefault("HTTP_ADDR", ":8080")
	logger.Info("starting HTTP server", slog.String("address", address))

	server := &http.Server{
		Addr:    address,
		Handler: router,
	}

	return runHTTPServer(ctx, server, logger)
}

func envOrDefault(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}

func runHTTPServer(ctx context.Context, server *http.Server, logger *slog.Logger) error {
	signalCtx, stop := signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)
	defer stop()

	serverErr := make(chan error, 1)
	go func() {
		serverErr <- server.ListenAndServe()
	}()

	select {
	case err := <-serverErr:
		return err
	case <-signalCtx.Done():
		stop()
	}

	logger.Info("shutting down HTTP server")

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := server.Shutdown(shutdownCtx); err != nil {
		_ = server.Close()
		return err
	}

	if err := <-serverErr; !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	logger.Info("HTTP server stopped")
	return nil
}
