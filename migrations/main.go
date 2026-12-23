// Command migrate applies only forward migrations to an existing service database.
package main

import (
	"context"
	"crypto/sha256"
	"embed"
	"fmt"
	"io/fs"
	"log"
	"os"
	"regexp"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

//go:embed forward/*/*.sql
var migrations embed.FS

var filename = regexp.MustCompile(`^[0-9]{3}_[a-z0-9_]+\.sql$`)

func main() {
	if len(os.Args) != 2 || os.Getenv("DATABASE_URL") == "" {
		log.Fatal("expected service name and DATABASE_URL")
	}
	service := os.Args[1]
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	conn, err := pgx.Connect(ctx, os.Getenv("DATABASE_URL"))
	if err != nil {
		log.Fatal("cannot connect to service database")
	}
	defer conn.Close(ctx) //nolint:errcheck // process is exiting
	if conn.Config().Database != service || conn.Config().User != service {
		log.Fatal("unexpected database or role")
	}
	if err := apply(ctx, conn, migrations, service); err != nil {
		log.Fatal(err)
	}
}

func apply(ctx context.Context, conn *pgx.Conn, files fs.FS, service string) error {
	dir := "forward/" + service
	entries, err := fs.ReadDir(files, dir)
	if err != nil || len(entries) == 0 {
		return fmt.Errorf("missing migrations for %s", service)
	}
	return pgx.BeginFunc(ctx, conn, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `SET LOCAL lock_timeout = '5s';
			SET LOCAL search_path = public;
			SELECT pg_advisory_xact_lock(733701);
			CREATE TABLE IF NOT EXISTS se7en_migrations (
				name text PRIMARY KEY, checksum text NOT NULL,
				applied_at timestamptz NOT NULL DEFAULT now()
			)`)
		if err != nil {
			return err
		}
		rows, err := tx.Query(ctx, "SELECT name, checksum FROM se7en_migrations ORDER BY name")
		if err != nil {
			return err
		}
		type record struct{ name, checksum string }
		history, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (record, error) {
			var r record
			err := row.Scan(&r.name, &r.checksum)
			return r, err
		})
		if err != nil {
			return err
		}
		if len(history) > len(entries) {
			return fmt.Errorf("%s: migration history is ahead of this release", service)
		}
		for i, entry := range entries {
			name := entry.Name()
			if !filename.MatchString(name) || !strings.HasPrefix(name, fmt.Sprintf("%03d_", i+1)) {
				return fmt.Errorf("invalid migration sequence at %s", name)
			}
			sql, err := fs.ReadFile(files, dir+"/"+name)
			if err != nil {
				return err
			}
			checksum := fmt.Sprintf("%x", sha256.Sum256(sql))
			if i < len(history) {
				if history[i] != (record{name, checksum}) {
					return fmt.Errorf("applied migration changed at %s", name)
				}
				continue
			}
			if _, err := tx.Exec(ctx, string(sql)); err != nil {
				return fmt.Errorf("%s/%s: %w", service, name, err)
			}
			if _, err := tx.Exec(ctx, "INSERT INTO se7en_migrations(name, checksum) VALUES ($1, $2)", name, checksum); err != nil {
				return err
			}
		}
		return nil
	})
}
