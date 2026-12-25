package chat

import (
	"context"
	"errors"
	"testing"

	"github.com/go-park-mail-ru/2026_2_se7en/internal/messenger/models"
	"github.com/google/uuid"
)

func TestPostgresAttachmentLifecycle(t *testing.T) {
	repo := postgresChatRepository(t)
	ctx := t.Context()
	author, peer, other := uuid.New(), uuid.New(), uuid.New()
	chat, err := repo.CreateGroup(ctx, author, "Attachments", nil, []uuid.UUID{peer})
	if err != nil {
		t.Fatal(err)
	}
	chatID := chat.Chat.ID
	file := models.Attachment{ID: uuid.New(), Kind: "image", Name: "фото.jpg", MIMEType: "image/jpeg", SizeBytes: 150, PreviewSize: 40, Width: 20, Height: 20}
	if err = repo.ReserveAttachment(ctx, author, chatID, file.ID); err != nil {
		t.Fatal(err)
	}
	if err = repo.FinishAttachment(ctx, file); err != nil {
		t.Fatal(err)
	}
	request := models.AttachmentSubmission{ClientID: uuid.New(), Uploads: []uuid.UUID{file.ID}}
	if _, _, err = repo.CreateAttachmentMessage(ctx, peer, chatID, request); !errors.Is(err, models.ErrInvalidChatOperation) {
		t.Fatalf("foreign upload: %v", err)
	}
	message, created, err := repo.CreateAttachmentMessage(ctx, author, chatID, request)
	if err != nil || !created || len(message.Attachments) != 1 {
		t.Fatalf("publish: %+v %v", message, err)
	}
	retry, created, err := repo.CreateAttachmentMessage(ctx, author, chatID, request)
	if err != nil || created || retry.ID != message.ID {
		t.Fatalf("retry: %+v %v", retry, err)
	}
	if _, err = repo.GetVisibleAttachment(ctx, other, chatID, file.ID); !errors.Is(err, models.ErrMessageNotFound) {
		t.Fatalf("outsider: %v", err)
	}
	allowed, err := repo.GetVisibleAttachment(ctx, peer, chatID, file.ID)
	if err != nil || allowed.PreviewSize != 40 {
		t.Fatalf("download: %+v %v", allowed, err)
	}
	history, err := repo.GetListMessages(ctx, peer, chatID, 10, nil)
	if err != nil || len(history) != 1 || len(history[0].Attachments) != 1 {
		t.Fatalf("history: %+v %v", history, err)
	}
	gallery, err := repo.ListVisibleAttachments(ctx, peer, chatID, "media", nil, 30)
	if err != nil || len(gallery) != 1 || gallery[0].ID != file.ID {
		t.Fatalf("gallery: %+v %v", gallery, err)
	}
	if _, _, err = repo.UpdateMessage(ctx, author, chatID, message.ID, "Подпись"); err != nil {
		t.Fatal(err)
	}
	if _, _, err = repo.UpdateMessage(ctx, author, chatID, message.ID, ""); err != nil {
		t.Fatal(err)
	}
	if _, _, err = repo.DeleteMessage(ctx, peer, chatID, message.ID, models.MessageDeleteScopeMe); err != nil {
		t.Fatal(err)
	}
	if _, err = repo.GetVisibleAttachment(ctx, peer, chatID, file.ID); !errors.Is(err, models.ErrMessageNotFound) {
		t.Fatalf("hidden attachment: %v", err)
	}
	if _, err = repo.GetVisibleAttachment(ctx, author, chatID, file.ID); err != nil {
		t.Fatal(err)
	}
	if _, _, err = repo.DeleteMessage(ctx, author, chatID, message.ID, models.MessageDeleteScopeEveryone); err != nil {
		t.Fatal(err)
	}
	if _, err = repo.GetVisibleAttachment(ctx, author, chatID, file.ID); !errors.Is(err, models.ErrMessageNotFound) {
		t.Fatalf("deleted attachment: %v", err)
	}
	expired := uuid.New()
	if err := repo.ReserveAttachment(ctx, author, chatID, expired); err != nil {
		t.Fatal(err)
	}
	repo.ExpireAttachment(ctx, expired)
	removed := map[uuid.UUID]bool{}
	if err := repo.PurgeAttachments(ctx, func(_ context.Context, id uuid.UUID) error {
		removed[id] = true
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if !removed[file.ID] || !removed[expired] {
		t.Fatalf("cleanup missed files: %v", removed)
	}

}
