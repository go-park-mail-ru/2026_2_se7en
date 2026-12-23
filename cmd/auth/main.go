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
	"time"

	"github.com/go-park-mail-ru/2026_2_se7en/config"
	"github.com/go-park-mail-ru/2026_2_se7en/internal/auth/router"
	grpcmiddleware "github.com/go-park-mail-ru/2026_2_se7en/internal/infrastructure/grpc/middleware"
	"github.com/go-park-mail-ru/2026_2_se7en/internal/infrastructure/grpc/transport"
	"github.com/go-park-mail-ru/2026_2_se7en/internal/infrastructure/http/csrf"
	"github.com/go-park-mail-ru/2026_2_se7en/internal/infrastructure/http/observability/logger"
	smtpMail "github.com/go-park-mail-ru/2026_2_se7en/internal/infrastructure/mail"
	"github.com/go-park-mail-ru/2026_2_se7en/internal/infrastructure/postgres"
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
		return fmt.Errorf("connect auth database: %w", err)
	}
	defer postgres.Close(db)

	mediaConnection, err := grpc.NewClient(
		cfg.MediaGRPCTarget,
		grpcTransport.Client("media.internal"),
		grpc.WithUnaryInterceptor(grpcmiddleware.RequestIDUnaryClientInterceptor),
	)
	if err != nil {
		return fmt.Errorf("create media client: %w", err)
	}
	defer mediaConnection.Close()

	messengerConnection, err := grpc.NewClient(
		cfg.MessengerGRPCTarget,
		grpcTransport.Client("messenger.internal"),
		grpc.WithUnaryInterceptor(grpcmiddleware.RequestIDUnaryClientInterceptor),
	)
	if err != nil {
		return fmt.Errorf("create messenger client: %w", err)
	}
	defer messengerConnection.Close()

	mailSender, err := smtpMail.FromEnv()
	if err != nil {
		return fmt.Errorf("load SMTP configuration: %w", err)
	}
	const deliveryResponseMargin = 5 * time.Second
	if mailSender.Host != "" && cfg.WriteTimeout > 0 {
		cfg.WriteTimeout = max(cfg.WriteTimeout, mailSender.Timeout+deliveryResponseMargin)
	}
	loginNotifications := smtpMail.NewLoginQueue(mailSender, mailSender.Timeout)
	defer func() {
		drainCtx, drainCancel := context.WithTimeout(context.Background(), cfg.ShutdownTimeout)
		defer drainCancel()
		if err := loginNotifications.Shutdown(drainCtx); err != nil {
			log.Warn("login notifications did not finish before shutdown")
		}
	}()
	handler, grpcServer := router.New(db, mediaConnection, messengerConnection, cfg.Origins, csrfTokens, log, mailSender, loginNotifications, grpcTransport.Server("messenger.internal"))
	httpServer := &http.Server{
		Addr:         cfg.Addr,
		Handler:      handler,
		ReadTimeout:  cfg.ReadTimeout,
		WriteTimeout: cfg.WriteTimeout,
		IdleTimeout:  cfg.IdleTimeout,
	}
	grpcListener, err := net.Listen("tcp", cfg.AuthGRPCAddr)
	if err != nil {
		return fmt.Errorf("listen auth grpc: %w", err)
	}
	defer grpcListener.Close()

	serverErrors := make(chan error, 2)
	go func() {
		if err := grpcServer.Serve(grpcListener); err != nil {
			serverErrors <- fmt.Errorf("auth grpc server: %w", err)
		}
	}()
	go func() {
		err := httpServer.ListenAndServe()
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			serverErrors <- fmt.Errorf("auth http server: %w", err)
		}
	}()

	log.Info("auth service started", "http_addr", cfg.Addr, "grpc_addr", cfg.AuthGRPCAddr)

	var serveErr error
	select {
	case <-ctx.Done():
	case serveErr = <-serverErrors:
		log.Error("auth service stopped", logger.Error(serveErr))
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), cfg.ShutdownTimeout)
	defer cancel()

	if err := httpServer.Shutdown(shutdownCtx); err != nil {
		log.Error("auth http shutdown failed", logger.Error(err))
	}
	grpcServer.GracefulStop()

	return serveErr
}
