package main

import (
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/go-park-mail-ru/2026_2_se7en/config"
	"github.com/go-park-mail-ru/2026_2_se7en/internal/infrastructure/http/csrf"
	"github.com/go-park-mail-ru/2026_2_se7en/internal/infrastructure/postgres"
	"github.com/go-park-mail-ru/2026_2_se7en/internal/messenger/router"
)

func TestHealthRoute(t *testing.T) {
	testDB := &postgres.DB{}
	csrfTokens, err := csrf.NewHMACHashToken("smoke-test-secret-with-at-least-32-bytes")
	if err != nil {
		t.Fatal(err)
	}
	handler, grpcServer, hub := router.New(testDB, nil, nil, nil, csrfTokens, slog.Default())
	defer grpcServer.Stop()
	defer hub.Shutdown()
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/health", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}
	if body := strings.TrimSpace(rec.Body.String()); body != `{"status":"ok"}` {
		t.Fatalf("body = %q, want status JSON", body)
	}
}

func TestConfigLoadUsesDefaults(t *testing.T) {
	t.Setenv("ADDR", "")
	t.Setenv("LOG_LEVEL", "")
	t.Setenv("DATABASE_URL", "postgres://example")
	t.Setenv("ORIGINS", "")
	t.Setenv("READ_TIMEOUT", "")
	t.Setenv("WRITE_TIMEOUT", "")
	t.Setenv("IDLE_TIMEOUT", "")
	t.Setenv("SHUTDOWN_TIMEOUT", "")

	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	want := config.Config{
		Addr:                ":8080",
		AuthGRPCAddr:        ":9090",
		AuthGRPCTarget:      "localhost:9090",
		MessengerGRPCAddr:   ":9090",
		MessengerGRPCTarget: "localhost:9091",
		MediaGRPCAddr:       ":9090",
		MediaGRPCTarget:     "localhost:9092",
		ReadTimeout:         5 * time.Second,
		WriteTimeout:        10 * time.Second,
		IdleTimeout:         time.Minute,
		ShutdownTimeout:     time.Minute,
		LogLevel:            "info",
		DatabaseURL:         "postgres://example",
	}
	if !reflect.DeepEqual(cfg, want) {
		t.Fatalf("config = %+v, want %+v", cfg, want)
	}
}

func TestConfigLoadRejectsInvalidValues(t *testing.T) {
	t.Run("missing database URL", func(t *testing.T) {
		t.Setenv("DATABASE_URL", "")
		if _, err := config.Load(); err == nil {
			t.Fatal("expected missing database URL error")
		}
	})

	t.Run("invalid duration", func(t *testing.T) {
		t.Setenv("DATABASE_URL", "postgres://example")
		t.Setenv("READ_TIMEOUT", "not-a-duration")
		if _, err := config.Load(); err == nil {
			t.Fatal("expected invalid duration error")
		}
	})

	t.Run("valid duration and overrides", func(t *testing.T) {
		t.Setenv("DATABASE_URL", "postgres://example")
		t.Setenv("ADDR", ":9090")
		t.Setenv("LOG_LEVEL", "debug")
		t.Setenv("ORIGINS", " http://localhost:3001, https://example.com ")
		t.Setenv("READ_TIMEOUT", "2s")
		t.Setenv("WRITE_TIMEOUT", "3s")
		t.Setenv("IDLE_TIMEOUT", "4s")
		t.Setenv("SHUTDOWN_TIMEOUT", "5s")
		cfg, err := config.Load()
		if err != nil {
			t.Fatal(err)
		}
		want := config.Config{
			Addr:                ":9090",
			AuthGRPCAddr:        ":9090",
			AuthGRPCTarget:      "localhost:9090",
			MessengerGRPCAddr:   ":9090",
			MessengerGRPCTarget: "localhost:9091",
			MediaGRPCAddr:       ":9090",
			MediaGRPCTarget:     "localhost:9092",
			ReadTimeout:         2 * time.Second,
			WriteTimeout:        3 * time.Second,
			IdleTimeout:         4 * time.Second,
			ShutdownTimeout:     5 * time.Second,
			LogLevel:            "debug",
			DatabaseURL:         "postgres://example",
			Origins:             []string{"http://localhost:3001", "https://example.com"},
		}
		if !reflect.DeepEqual(cfg, want) {
			t.Fatalf("config = %+v, want %+v", cfg, want)
		}
	})
}

func TestStorageRequiresDatabaseURL(t *testing.T) {
	if _, err := postgres.Connect(context.Background(), "", slog.Default()); err == nil {
		t.Fatal("expected missing database URL error")
	}
	postgres.Close(nil)
}
