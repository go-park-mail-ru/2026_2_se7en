package chat

import (
	"context"
	"errors"
	"log/slog"
	"testing"
	"time"

	"github.com/go-park-mail-ru/2026_2_se7en/internal/messenger/models"
	"github.com/google/uuid"
	"github.com/pashagolub/pgxmock/v5"
)

var messageOperationColumns = []string{
	"id", "user_id", "chat_id", "reply_to_message_id", "sticker_id", "content",
	"is_edited", "is_read", "type", "created_at", "updated_at", "deleted_at",
	"is_deleted", "deleted_for_me",
}

func TestChatRepository_GetListMessagesIncludesReplyPreview(t *testing.T) {
	pool, err := pgxmock.NewPool()
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()

	repo := NewChatRepository(pool, slog.Default())
	userID, chatID, messageID, authorID, replyID := uuid.New(), uuid.New(), uuid.New(), uuid.New(), uuid.New()
	now := time.Now()
	content, replyContent := "reply message", "original message"
	pool.ExpectQuery("select m.id").
		WithArgs(userID, &chatID, "", (*uuid.UUID)(nil), (*uuid.UUID)(nil), 20, false, (*uuid.UUID)(nil)).
		WillReturnRows(pgxmock.NewRows([]string{
			"id", "user_id", "chat_id", "sticker_id", "content",
			"is_edited", "is_read", "type", "created_at", "updated_at", "deleted_at",
			"is_deleted", "deleted_for_me", "reply_id", "reply_user_id",
			"reply_sticker_id", "reply_content", "reply_is_deleted", "chat_name", "peer_id", "views_count", "comments_count",
		}).AddRow(
			messageID, userID, chatID, nil, &content, false, false, "text",
			now, now, nil, false, false, replyID.String(), authorID.String(), nil, &replyContent, false, "", nil, 3, 0,
		))

	messages, err := repo.GetListMessages(context.Background(), userID, chatID, 20, nil)
	if err != nil || len(messages) != 1 || messages[0].ReplyTo == nil {
		t.Fatalf("messages=%+v err=%v cause=%v", messages, err, errors.Unwrap(err))
	}
	if messages[0].ViewsCount != 3 {
		t.Errorf("views count = %d, want 3", messages[0].ViewsCount)
	}
	reply := messages[0].ReplyTo
	if reply.ID != replyID || reply.UserID != authorID || reply.Nickname != "" ||
		reply.Content == nil || *reply.Content != replyContent || reply.IsDeleted {
		t.Fatalf("unexpected reply preview: %+v", reply)
	}
	if err := pool.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestChatRepository_CreateMessageReturnsReplyPreview(t *testing.T) {
	pool, err := pgxmock.NewPool()
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()

	repo := NewChatRepository(pool, slog.Default())
	userID, chatID, messageID, authorID, replyID := uuid.New(), uuid.New(), uuid.New(), uuid.New(), uuid.New()
	now := time.Now()
	content, replyContent := "reply message", "original message"

	pool.ExpectBegin()
	pool.ExpectQuery("select c.type, role.type").
		WithArgs(pgxmock.AnyArg(), pgxmock.AnyArg()).
		WillReturnRows(pgxmock.NewRows([]string{"type", "role"}).AddRow("dialog", "member"))
	pool.ExpectQuery("select reply.id").
		WithArgs(pgxmock.AnyArg(), pgxmock.AnyArg(), pgxmock.AnyArg(), pgxmock.AnyArg()).
		WillReturnRows(pgxmock.NewRows([]string{
			"id", "user_id", "sticker_id", "content", "is_deleted",
		}).AddRow(replyID, authorID, nil, &replyContent, false))
	pool.ExpectQuery("insert into message").
		WithArgs(
			pgxmock.AnyArg(),
			pgxmock.AnyArg(),
			pgxmock.AnyArg(),
			pgxmock.AnyArg(),
			pgxmock.AnyArg(),
			pgxmock.AnyArg(),
			pgxmock.AnyArg(),
		).
		WillReturnRows(pgxmock.NewRows([]string{
			"id", "user_id", "chat_id", "reply_to_message_id", "sticker_id", "content",
			"is_edited", "is_read", "type", "created_at", "updated_at",
		}).AddRow(messageID, userID, chatID, replyID.String(), nil, &content, false, false, "text", now, now))
	pool.ExpectCommit()

	message, err := repo.CreateMessage(context.Background(), userID, chatID, &replyID, nil, &content, "text")
	if err != nil || message == nil || message.ReplyTo == nil {
		t.Fatalf("message=%+v err=%v cause=%v", message, err, errors.Unwrap(err))
	}
	if message.ReplyTo.ID != replyID || message.ReplyTo.UserID != authorID ||
		message.ReplyTo.Nickname != "" || message.ReplyTo.Content == nil ||
		*message.ReplyTo.Content != replyContent {
		t.Fatalf("unexpected reply preview: %+v", message.ReplyTo)
	}
	if err := pool.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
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
	if !errors.Is(err, models.ErrChatPermissionDenied) || changed || message != nil {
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
