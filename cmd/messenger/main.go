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
	grpcmiddleware "github.com/go-park-mail-ru/2026_2_se7en/internal/infrastructure/grpc/middleware"
	"github.com/go-park-mail-ru/2026_2_se7en/internal/infrastructure/grpc/transport"
	"github.com/go-park-mail-ru/2026_2_se7en/internal/infrastructure/http/csrf"
	"github.com/go-park-mail-ru/2026_2_se7en/internal/infrastructure/http/observability/logger"
	"github.com/go-park-mail-ru/2026_2_se7en/internal/infrastructure/postgres"
	"github.com/go-park-mail-ru/2026_2_se7en/internal/messenger/router"
	"github.com/joho/godotenv"
	"google.golang.org/grpc"
)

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
	csrfTokens, err := csrf.NewHMACHashToken(cfg.CSRFSecret)
	if err != nil {
		return fmt.Errorf("init csrf tokens: %w", err)
	}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	db, err := postgres.Connect(ctx, cfg.DatabaseURL, log)
	if err != nil {
		return fmt.Errorf("connect messenger database: %w", err)
	}
	defer postgres.Close(db)
	authConnection, err := grpc.NewClient(cfg.AuthGRPCTarget,
		grpcTransport.Client("auth.internal"),
		grpc.WithUnaryInterceptor(grpcmiddleware.RequestIDUnaryClientInterceptor))
	if err != nil {
		return fmt.Errorf("create auth client: %w", err)
	}
	defer authConnection.Close()
	mediaConnection, err := grpc.NewClient(cfg.MediaGRPCTarget,
		grpcTransport.Client("media.internal"),
		grpc.WithUnaryInterceptor(grpcmiddleware.RequestIDUnaryClientInterceptor))
	if err != nil {
		return fmt.Errorf("create media client: %w", err)
	}
	defer mediaConnection.Close()

	handler, grpcServer, hub := router.New(db, authConnection, mediaConnection, cfg.Origins, csrfTokens, log, grpcTransport.Server("auth.internal"))
	go router.RunAttachmentCleanup(ctx, db, mediaConnection, log)
	httpServer := &http.Server{
		Addr: cfg.Addr, Handler: handler,
		ReadTimeout: cfg.ReadTimeout, WriteTimeout: cfg.WriteTimeout, IdleTimeout: cfg.IdleTimeout,
	}

	grpcListener, err := net.Listen("tcp", cfg.MessengerGRPCAddr)
	if err != nil {
		return fmt.Errorf("listen messenger grpc: %w", err)
	}
	defer grpcListener.Close()
	serverErrors := make(chan error, 2)
	go func() {
		if err := grpcServer.Serve(grpcListener); err != nil {
			serverErrors <- fmt.Errorf("messenger grpc server: %w", err)
		}
	}()
	go func() {
		if err := httpServer.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			serverErrors <- fmt.Errorf("messenger http server: %w", err)
		}
	}()
	log.Info("messenger service started", "http_addr", cfg.Addr, "grpc_addr", cfg.MessengerGRPCAddr)
	var serveErr error
	select {
	case <-ctx.Done():
	case serveErr = <-serverErrors:
		log.Error("messenger service stopped", logger.Error(serveErr))
	}
	hub.Shutdown()
	shutdownCtx, cancel := context.WithTimeout(context.Background(), cfg.ShutdownTimeout)
	defer cancel()
	if err := httpServer.Shutdown(shutdownCtx); err != nil {
		log.Error("messenger http shutdown failed", logger.Error(err))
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
