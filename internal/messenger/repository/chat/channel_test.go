package chat

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"strings"
	"testing"

	"github.com/go-park-mail-ru/2026_2_se7en/internal/messenger/models"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestPrivateChannelPostgres(t *testing.T) {
	dsn := os.Getenv("SE7EN_CHANNEL_TEST_DSN")
	if dsn == "" {
		t.Skip("set SE7EN_CHANNEL_TEST_DSN to run against PostgreSQL")
	}

	ctx := context.Background()
	db, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	schema := pgx.Identifier{"test_channel_" + uuid.New().String()}.Sanitize()
	if _, err := db.Exec(ctx, "create schema "+schema); err != nil {
		t.Fatal(err)
	}
	defer db.Exec(ctx, "drop schema "+schema+" cascade")

	config, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		t.Fatal(err)
	}
	config.ConnConfig.RuntimeParams["search_path"] = schema
	pool, err := pgxpool.NewWithConfig(ctx, config)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	sql, err := os.ReadFile("../../../../migrations/messenger/001_init.sql")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, string(sql)); err != nil {
		t.Fatal(err)
	}

	migration, err := os.ReadFile("../../../../migrations/messenger/006_channel_read_position.sql")
	if err != nil {
		t.Fatal(err)
	}
	up, down, ok := strings.Cut(string(migration), "---- create above / drop below ----")
	if !ok {
		t.Fatal("missing migration boundary")
	}
	for _, sql := range []string{down, up} {
		if _, err := pool.Exec(ctx, sql); err != nil {
			t.Fatal(err)
		}
	}

	repo := NewChatRepository(pool, slog.Default())
	owner, admin, subscriber, lateSubscriber, outsider := uuid.New(), uuid.New(), uuid.New(), uuid.New(), uuid.New()
	channel, err := repo.CreateChannel(ctx, owner, "Объявления", nil)
	if err != nil {
		t.Fatal(err)
	}
	if channel.Chat.Type != "channel" || channel.Role != "creator" {
		t.Fatalf("unexpected channel: %+v", channel)
	}
	id := channel.Chat.ID
	if _, err := repo.GetChat(ctx, outsider, id); !errors.Is(err, models.ErrChatNotFound) {
		t.Fatalf("outsider detail: %v", err)
	}
	for _, user := range []uuid.UUID{admin, subscriber} {
		if _, err := repo.AddMember(ctx, owner, id, user); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := repo.UpdateMemberRole(ctx, owner, id, admin, "admin"); err != nil {
		t.Fatal(err)
	}
	content := "Новый пост"
	if _, err := repo.CreateMessage(ctx, subscriber, id, nil, nil, &content, "text"); !errors.Is(err, models.ErrChatPermissionDenied) {
		t.Fatalf("subscriber published or returned wrong error: %v", err)
	}
	_, err = repo.CreateMessage(ctx, admin, id, nil, nil, &content, "text")
	if err != nil {
		t.Fatal(err)
	}
	if posts, err := repo.GetListMessages(ctx, outsider, id, 20, nil); err != nil || len(posts) != 0 {
		t.Fatalf("outsider history: %d posts, %v", len(posts), err)
	}
	if _, err := repo.AddMember(ctx, admin, id, lateSubscriber); err != nil {
		t.Fatal(err)
	}
	if err := repo.RemoveMember(ctx, lateSubscriber, id, lateSubscriber); err != nil {
		t.Fatal(err)
	}
	if err := repo.DeleteChat(ctx, admin, id); !errors.Is(err, models.ErrChatPermissionDenied) {
		t.Fatalf("admin delete: %v", err)
	}
	if err := repo.DeleteChat(ctx, owner, id); err != nil {
		t.Fatal(err)
	}
}
