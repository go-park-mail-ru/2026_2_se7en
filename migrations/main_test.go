package main

import (
	"fmt"
	"os"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/jackc/pgx/v5"
)

// CI supplies a disposable cluster whose messenger role can create databases.
func TestForward(t *testing.T) {
	dsn := os.Getenv("SE7EN_MIGRATION_TEST_DSN")
	if dsn == "" {
		t.Skip("set SE7EN_MIGRATION_TEST_DSN for a disposable PostgreSQL cluster")
	}
	ctx := t.Context()
	admin, err := pgx.Connect(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer admin.Close(ctx) //nolint:errcheck // test cleanup
	for service, files := range map[string][]string{
		"auth":      {"001_init.sql", "006_registration_send.sql"},
		"media":     {"001_init.sql"},
		"messenger": {"001_init.sql", "008_message_views.sql", "009_channel_comments.sql", "009_seed_stickers.sql"},
	} {
		t.Run(service, func(t *testing.T) {
			cfg := admin.Config().Copy()
			cfg.Database = fmt.Sprintf("ci_%s_%d", service, os.Getpid())
			if _, err := admin.Exec(ctx, "CREATE DATABASE "+cfg.Database); err != nil {
				t.Fatal(err)
			}
			defer func() {
				if _, err := admin.Exec(ctx, "DROP DATABASE "+cfg.Database); err != nil {
					t.Error(err)
				}
			}()
			conn, err := pgx.ConnectConfig(ctx, cfg)
			if err != nil {
				t.Fatal(err)
			}
			defer conn.Close(ctx) //nolint:errcheck // test cleanup
			for _, name := range files {
				sql, err := os.ReadFile(service + "/" + name)
				if err != nil {
					t.Fatal(err)
				}
				up, _, _ := strings.Cut(string(sql), "---- create above / drop below ----")
				if _, err := conn.Exec(ctx, up); err != nil {
					t.Fatal(err)
				}
			}
			for range 2 {
				if err := apply(ctx, conn, migrations, service); err != nil {
					t.Fatal(err)
				}
			}
			path := "forward/" + service + "/"
			sample := fstest.MapFS{}
			entries, err := migrations.ReadDir("forward/" + service)
			if err != nil {
				t.Fatal(err)
			}
			for _, entry := range entries {
				name := path + entry.Name()
				data, err := migrations.ReadFile(name)
				if err != nil {
					t.Fatal(err)
				}
				sample[name] = &fstest.MapFile{Data: data}
			}
			next := fmt.Sprintf("%s%03d_example.sql", path, len(entries)+1)
			sample[next] = &fstest.MapFile{Data: []byte("CREATE TABLE example (id int); SELECT 1/0")}
			if err := apply(ctx, conn, sample, service); err == nil {
				t.Fatal("broken migration passed")
			}
			sample[next].Data = []byte("CREATE TABLE example (id int)")
			if err := apply(ctx, conn, sample, service); err != nil {
				t.Fatal(err)
			}
			sample[next].Data = []byte("SELECT 1")
			if err := apply(ctx, conn, sample, service); err == nil {
				t.Fatal("changed migration passed")
			}
		})
	}
}
