package chat

import (
	"context"
	"strings"

	"github.com/go-park-mail-ru/2026_2_se7en/internal/infrastructure/http/observability/logger"
	"github.com/go-park-mail-ru/2026_2_se7en/internal/messenger/models"
	"github.com/google/uuid"
)

func (uc *ChatUsecaseImpl) GetListMessages(ctx context.Context, userID, chatID uuid.UUID, limit int, before *uuid.UUID) ([]models.Message, error) {
	if _, err := uc.repo.GetChat(ctx, userID, chatID); err != nil {
		uc.log.ErrorContext(ctx, "GetListMessages failed", logger.Error(err))

		return nil, err
	}

	if before != nil {
		exists, err := uc.repo.MessageExists(ctx, chatID, *before)
		if err != nil {
			uc.log.ErrorContext(ctx, "GetListMessages failed", logger.Error(err))

			return nil, err
		}

		if !exists {
			return nil, models.ErrMessageNotFound
		}
	}

	messages, err := uc.repo.GetListMessages(ctx, userID, chatID, limit, before)
	if err != nil {
		return nil, err
	}
	if err := uc.enrichReplyPreviews(ctx, messages); err != nil {
		uc.log.ErrorContext(ctx, "GetListMessages profile lookup failed", logger.Error(err))
		return nil, err
	}
	return messages, nil
}

func (uc *ChatUsecaseImpl) CreateMessage(ctx context.Context, userID, chatID uuid.UUID, replyToMessageID, stickerID *uuid.UUID, content *string, messageType string) (*models.Message, error) {
	message, err := uc.repo.CreateMessage(ctx, userID, chatID, replyToMessageID, stickerID, content, messageType)
	if err != nil || message == nil {
		return message, err
	}
	if err := uc.enrichReplyPreviews(ctx, []models.Message{*message}); err != nil {
		uc.log.ErrorContext(ctx, "CreateMessage profile lookup failed", logger.Error(err))
		return nil, err
	}
	return message, nil
}

func (uc *ChatUsecaseImpl) enrichReplyPreviews(ctx context.Context, messages []models.Message) error {
	ids := make([]uuid.UUID, 0, len(messages))
	seen := make(map[uuid.UUID]struct{}, len(messages))
	for i := range messages {
		if messages[i].ReplyTo == nil || messages[i].ReplyTo.UserID == uuid.Nil {
			continue
		}
		id := messages[i].ReplyTo.UserID
		if _, exists := seen[id]; exists {
			continue
		}
		seen[id] = struct{}{}
		ids = append(ids, id)
	}
	if len(ids) == 0 {
		return nil
	}

	profiles, err := uc.userClient.GetProfiles(ctx, ids)
	if err != nil {
		return err
	}
	for i := range messages {
		if messages[i].ReplyTo == nil || messages[i].ReplyTo.UserID == uuid.Nil {
			continue
		}
		nickname := "Пользователь"
		if profile := profiles[messages[i].ReplyTo.UserID]; profile != nil && strings.TrimSpace(profile.Nickname) != "" {
			nickname = profile.Nickname
		}
		messages[i].ReplyTo.Nickname = nickname
	}
	return nil
}

func (uc *ChatUsecaseImpl) MarkMessageRead(ctx context.Context, userID, chatID, messageID uuid.UUID) (bool, error) {
	changed, err := uc.repo.MarkMessageRead(ctx, userID, chatID, messageID)
	if err != nil || changed {
		if err != nil {
			uc.log.ErrorContext(ctx, "MarkMessageRead failed", logger.Error(err))
		}

		return changed, err
	}

	if _, err := uc.repo.GetChat(ctx, userID, chatID); err != nil {
		uc.log.ErrorContext(ctx, "MarkMessageRead failed", logger.Error(err))

		return false, err
	}

	authorID, err := uc.repo.GetMessageAuthor(ctx, chatID, messageID)
	if err != nil {
		uc.log.ErrorContext(ctx, "MarkMessageRead failed", logger.Error(err))

		return false, err
	}

	if authorID == userID {
		return false, models.ErrInvalidChatOperation
	}

	return false, nil
}
