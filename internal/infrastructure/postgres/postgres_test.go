package postgres

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
)

func TestPoolLifecycleAndAcquireDeadline(t *testing.T) {
	dsn := os.Getenv("HW3_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("HW3_POSTGRES_DSN is not set")
	}
	db, err := Connect(t.Context(), dsn, slog.Default())
	if err != nil {
		t.Fatal(err)
	}
	defer Close(db)

	var user, timeout string
	if err := db.QueryRow(t.Context(), "select current_user, current_setting('statement_timeout')").Scan(&user, &timeout); err != nil {
		t.Fatal(err)
	}
	if user != "auth_app" || timeout != "1s" {
		t.Fatalf("user=%s timeout=%s", user, timeout)
	}
	for range 25 {
		rows, err := db.Query(t.Context(), "select generate_series(1,3)")
		if err != nil {
			t.Fatal(err)
		}
		for rows.Next() {
			var n int
			if err := rows.Scan(&n); err != nil {
				t.Fatal(err)
			}
		}
		if err := rows.Err(); err != nil {
			t.Fatal(err)
		}
		rows.Close()
		tx, err := db.Begin(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		if _, err := tx.Exec(t.Context(), "select 1"); err != nil {
			t.Fatal(err)
		}
		if err := tx.Commit(t.Context()); err != nil {
			t.Fatal(err)
		}
		_ = tx.Rollback(t.Context())
	}
	rows, err := db.Query(t.Context(), "select generate_series(1,3)")
	if err != nil {
		t.Fatal(err)
	}
	rows.Close()
	var n int
	if err := db.QueryRow(t.Context(), "select 1 where false").Scan(&n); !errors.Is(err, pgx.ErrNoRows) {
		t.Fatalf("no rows: %v", err)
	}
	if err := db.QueryRow(t.Context(), "select 1/0").Scan(&n); err == nil {
		t.Fatal("expected SQL error")
	}
	tx, err := db.Begin(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if err := tx.Rollback(t.Context()); err != nil {
		t.Fatal(err)
	}

	held := make([]interface{ Release() }, 0, 10)
	for range 10 {
		conn, err := db.pool.Acquire(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		held = append(held, conn)
	}
	defer func() {
		for _, conn := range held {
			conn.Release()
		}
	}()
	start := time.Now()
	_, err = db.Exec(t.Context(), "select 1")
	elapsed := time.Since(start)
	if !errors.Is(err, context.DeadlineExceeded) || elapsed < 400*time.Millisecond || elapsed > 2*time.Second {
		t.Fatalf("acquire: error=%v elapsed=%s", err, elapsed)
	}
	t.Logf("all 10 connections occupied; next acquisition failed after %s", elapsed)
	for _, conn := range held {
		conn.Release()
	}
	held = nil
	if err := db.QueryRow(t.Context(), "select 1").Scan(&n); err != nil {
		t.Fatal(err)
	}
	if db.pool.Stat().AcquiredConns() != 0 {
		t.Fatal("connection leak")
	}
}
