package chat

import (
	"context"
	"errors"
	"log/slog"
	"testing"
	"time"

	"github.com/go-park-mail-ru/2026_2_se7en/internal/models"
	"github.com/go-park-mail-ru/2026_2_se7en/internal/usecase/apperrors"
	"github.com/google/uuid"
	"github.com/pashagolub/pgxmock/v5"
)

var messageOperationColumns = []string{
	"id", "user_id", "chat_id", "reply_to_message_id", "sticker_id", "content",
	"is_edited", "is_read", "type", "created_at", "updated_at", "deleted_at",
	"is_deleted", "deleted_for_me",
}

func TestChatRepository_UpdateMessageUnchangedSkipsEditHistory(t *testing.T) {
	pool, err := pgxmock.NewPool()
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()

	repo := NewChatRepository(pool, slog.Default())
	userID, chatID, messageID := uuid.New(), uuid.New(), uuid.New()
	now := time.Now()
	content := "same text"

	pool.ExpectBegin()
	pool.ExpectQuery("select m.id").
		WithArgs(userID, chatID, messageID).
		WillReturnRows(pgxmock.NewRows(messageOperationColumns).AddRow(
			messageID, userID, chatID, nil, nil, &content, false, false, "text",
			now, now, nil, false, false,
		))
	pool.ExpectCommit()

	message, changed, err := repo.UpdateMessage(context.Background(), userID, chatID, messageID, content)
	if err != nil || changed || message == nil || message.Content == nil || *message.Content != content {
		t.Fatalf("message=%+v changed=%t err=%v", message, changed, err)
	}
	if err := pool.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestChatRepository_DeleteMessageForMeHidesOnlyCurrentUser(t *testing.T) {
	pool, err := pgxmock.NewPool()
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()

	repo := NewChatRepository(pool, slog.Default())
	userID, authorID, chatID, messageID := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	now := time.Now()
	content := "visible to others"

	pool.ExpectBegin()
	pool.ExpectQuery("select m.id").
		WithArgs(userID, chatID, messageID).
		WillReturnRows(pgxmock.NewRows(messageOperationColumns).AddRow(
			messageID, authorID, chatID, nil, nil, &content, false, false, "text",
			now, now, nil, false, false,
		))
	pool.ExpectExec("insert into message_hidden_for_user").
		WithArgs(messageID, userID).
		WillReturnResult(pgxmock.NewResult("INSERT", 1))
	pool.ExpectCommit()

	message, changed, err := repo.DeleteMessage(context.Background(), userID, chatID, messageID, models.MessageDeleteScopeMe)
	if err != nil || !changed || message == nil || !message.IsDeleted || !message.DeletedForMe || message.Content != nil {
		t.Fatalf("message=%+v changed=%t err=%v", message, changed, err)
	}
	if err := pool.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestChatRepository_DeleteMessageForEveryoneRequiresAuthor(t *testing.T) {
	pool, err := pgxmock.NewPool()
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()

	repo := NewChatRepository(pool, slog.Default())
	userID, authorID, chatID, messageID := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	now := time.Now()
	content := "another user's message"

	pool.ExpectBegin()
	pool.ExpectQuery("select m.id").
		WithArgs(userID, chatID, messageID).
		WillReturnRows(pgxmock.NewRows(messageOperationColumns).AddRow(
			messageID, authorID, chatID, nil, nil, &content, false, false, "text",
			now, now, nil, false, false,
		))
	pool.ExpectRollback()

	message, changed, err := repo.DeleteMessage(context.Background(), userID, chatID, messageID, models.MessageDeleteScopeEveryone)
	if !errors.Is(err, apperrors.ErrChatPermissionDenied) || changed || message != nil {
		t.Fatalf("message=%+v changed=%t err=%v", message, changed, err)
	}
	if err := pool.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestChatRepository_UpdateMessageStoresPreviousContent(t *testing.T) {
	pool, err := pgxmock.NewPool()
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()

	repo := NewChatRepository(pool, slog.Default())
	userID, chatID, messageID := uuid.New(), uuid.New(), uuid.New()
	now := time.Now()
	oldContent, newContent := "before edit", "after edit"

	pool.ExpectBegin()
	pool.ExpectQuery("select m.id").
		WithArgs(userID, chatID, messageID).
		WillReturnRows(pgxmock.NewRows(messageOperationColumns).AddRow(
			messageID, userID, chatID, nil, nil, &oldContent, false, false, "text",
			now, now, nil, false, false,
		))
	pool.ExpectExec("insert into message_edit").
		WithArgs(messageID, oldContent).
		WillReturnResult(pgxmock.NewResult("INSERT", 1))
	pool.ExpectQuery("update message").
		WithArgs(messageID, chatID, newContent).
		WillReturnRows(pgxmock.NewRows([]string{
			"id", "user_id", "chat_id", "reply_to_message_id", "sticker_id", "content",
			"is_edited", "is_read", "type", "created_at", "updated_at",
		}).AddRow(messageID, userID, chatID, nil, nil, &newContent, true, false, "text", now, now))
	pool.ExpectCommit()

	message, changed, err := repo.UpdateMessage(context.Background(), userID, chatID, messageID, newContent)
	if err != nil || !changed || message == nil || message.Content == nil ||
		*message.Content != newContent || !message.IsEdited {
		t.Fatalf("message=%+v changed=%t err=%v", message, changed, err)
	}
	if err := pool.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestChatRepository_DeleteMessageForEveryoneRemovesContent(t *testing.T) {
	pool, err := pgxmock.NewPool()
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()

	repo := NewChatRepository(pool, slog.Default())
	userID, chatID, messageID := uuid.New(), uuid.New(), uuid.New()
	now := time.Now()
	content := "deleted for everyone"
	deletedAt := now.Add(time.Second)

	pool.ExpectBegin()
	pool.ExpectQuery("select m.id").
		WithArgs(userID, chatID, messageID).
		WillReturnRows(pgxmock.NewRows(messageOperationColumns).AddRow(
			messageID, userID, chatID, nil, nil, &content, false, false, "text",
			now, now, nil, false, false,
		))
	pool.ExpectQuery("update message").
		WithArgs(messageID, chatID).
		WillReturnRows(pgxmock.NewRows([]string{"deleted_at", "updated_at"}).AddRow(&deletedAt, deletedAt))
	pool.ExpectCommit()

	message, changed, err := repo.DeleteMessage(
		context.Background(), userID, chatID, messageID, models.MessageDeleteScopeEveryone,
	)
	if err != nil || !changed || message == nil || !message.IsDeleted || message.DeletedForMe ||
		message.Content != nil || message.StickerID != nil {
		t.Fatalf("message=%+v changed=%t err=%v cause=%v", message, changed, err, errors.Unwrap(err))
	}
	if err := pool.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
