package chat

import (
	"context"
	"errors"

	"github.com/go-park-mail-ru/2026_2_se7en/internal/messenger/models"
	"github.com/google/uuid"
)

func (uc *ChatUsecaseImpl) RecordMessageViews(ctx context.Context, userID, chatID uuid.UUID, messageIDs []uuid.UUID) ([]models.MessageViewsCount, error) {
	if len(messageIDs) == 0 {
		return []models.MessageViewsCount{}, nil
	}
	if _, err := uc.repo.GetChat(ctx, userID, chatID); err != nil {
		if !errors.Is(err, models.ErrChatNotFound) {
			return nil, err
		}
		if _, previewErr := uc.repo.PreviewChannel(ctx, userID, chatID); previewErr != nil {
			return nil, err
		}
	}
	return uc.repo.RecordMessageViews(ctx, userID, chatID, messageIDs)
}
