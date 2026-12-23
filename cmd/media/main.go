package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"

	"github.com/go-park-mail-ru/2026_2_se7en/config"
	"github.com/go-park-mail-ru/2026_2_se7en/internal/infrastructure/grpc/transport"
	"github.com/go-park-mail-ru/2026_2_se7en/internal/infrastructure/http/observability/logger"
	"github.com/go-park-mail-ru/2026_2_se7en/internal/infrastructure/postgres"
	"github.com/go-park-mail-ru/2026_2_se7en/internal/media/router"
	"github.com/joho/godotenv"
)

const uploadDir = "./uploads"

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run() error {
	if err := godotenv.Load(); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("load .env: %w", err)
	}

	cfg, err := config.Load()
	if err != nil {
		return fmt.Errorf("load config: %w", err)
	}

	log, err := logger.InitLogger(cfg.LogLevel)
	if err != nil {
		return fmt.Errorf("init logger: %w", err)
	}
	slog.SetDefault(log)

	grpcTransport, err := transport.Load(cfg.GRPCTLSDir)
	if err != nil {
		return fmt.Errorf("init gRPC transport: %w", err)
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	db, err := postgres.Connect(ctx, cfg.DatabaseURL, log)
	if err != nil {
		return fmt.Errorf("connect media database: %w", err)
	}
	defer postgres.Close(db)

	handler, grpcServer := router.New(db, uploadDir, log, grpcTransport.Server("auth.internal", "messenger.internal"))
	grpcListener, err := net.Listen("tcp", cfg.MediaGRPCAddr)
	if err != nil {
		return fmt.Errorf("listen media grpc: %w", err)
	}
	defer grpcListener.Close()
	httpServer := &http.Server{
		Addr:         cfg.Addr,
		Handler:      handler,
		ReadTimeout:  cfg.ReadTimeout,
		WriteTimeout: cfg.WriteTimeout,
		IdleTimeout:  cfg.IdleTimeout,
	}

	serverErrors := make(chan error, 2)
	go func() {
		if err := grpcServer.Serve(grpcListener); err != nil {
			serverErrors <- fmt.Errorf("media grpc server: %w", err)
		}
	}()
	go func() {
		if err := httpServer.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			serverErrors <- fmt.Errorf("media http server: %w", err)
		}
	}()

	log.Info("media service started", "http_addr", cfg.Addr, "grpc_addr", cfg.MediaGRPCAddr)

	var serveErr error
	select {
	case <-ctx.Done():
	case serveErr = <-serverErrors:
		log.Error("media service stopped", logger.Error(serveErr))
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), cfg.ShutdownTimeout)
	defer cancel()

	if err := httpServer.Shutdown(shutdownCtx); err != nil {
		log.Error("media http shutdown failed", logger.Error(err))
	}

	grpcStopped := make(chan struct{})
	go func() {
		grpcServer.GracefulStop()
		close(grpcStopped)
	}()
	select {
	case <-grpcStopped:
	case <-shutdownCtx.Done():
		grpcServer.Stop()
	}

	return serveErr
}
