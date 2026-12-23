package chat

import (
	"errors"
	"log/slog"
	"slices"
	"testing"

	"github.com/go-park-mail-ru/2026_2_se7en/internal/messenger/models"
	"github.com/google/uuid"
	"github.com/pashagolub/pgxmock/v5"
)

func TestRecordMessageViewsPairsCountsByID(t *testing.T) {
	pool, err := pgxmock.NewPool()
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	viewer, chat, first, second, missing := uuid.New(), uuid.New(), uuid.New(), uuid.New(), uuid.New()
	request := []uuid.UUID{first, missing, second}
	pool.ExpectBegin()
	pool.ExpectQuery("with eligible").WithArgs(chat, viewer, request).WillReturnRows(
		pgxmock.NewRows([]string{"id", "changed"}).AddRow(first, true).AddRow(second, false))
	pool.ExpectQuery("select id,").WithArgs([]uuid.UUID{first, second}).WillReturnRows(
		pgxmock.NewRows([]string{"id", "count"}).AddRow(second, 3).AddRow(first, 2))
	pool.ExpectCommit()
	got, err := NewChatRepository(pool, slog.Default()).RecordMessageViews(t.Context(), viewer, chat, request)
	want := []models.MessageViewsCount{{MessageID: second, ViewsCount: 3, Changed: false}, {MessageID: first, ViewsCount: 2, Changed: true}}
	if err != nil || !slices.Equal(got, want) {
		t.Fatalf("got %+v, %v; want %+v", got, err, want)
	}
	if err := pool.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestRecordMessageViewsRollsBackOnCountFailure(t *testing.T) {
	pool, err := pgxmock.NewPool()
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	viewer, chat, post := uuid.New(), uuid.New(), uuid.New()
	failure := errors.New("count unavailable")
	ids := []uuid.UUID{post}
	pool.ExpectBegin()
	pool.ExpectQuery("with eligible").WithArgs(chat, viewer, ids).WillReturnRows(
		pgxmock.NewRows([]string{"id", "changed"}).AddRow(post, true))
	pool.ExpectQuery("select id,").WithArgs(ids).WillReturnError(failure)
	pool.ExpectRollback()
	got, err := NewChatRepository(pool, slog.Default()).RecordMessageViews(t.Context(), viewer, chat, ids)
	if !errors.Is(err, failure) || got != nil {
		t.Fatalf("got %+v, %v", got, err)
	}
	if err := pool.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
