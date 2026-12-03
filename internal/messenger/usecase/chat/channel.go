package chat

import (
	"context"

	"github.com/go-park-mail-ru/2026_2_se7en/internal/messenger/models"
	"github.com/google/uuid"
)

func (uc *ChatUsecaseImpl) CreateChannel(ctx context.Context, userID uuid.UUID, name string, description *string, public, commentsEnabled bool) (*models.ChatDetail, error) {
	return uc.repo.CreateChannel(ctx, userID, name, description, public, commentsEnabled)
}

func (uc *ChatUsecaseImpl) AdvanceChannelRead(ctx context.Context, userID, chatID, messageID uuid.UUID) (bool, error) {
	return uc.repo.AdvanceChannelRead(ctx, userID, chatID, messageID)
}

func (uc *ChatUsecaseImpl) PreviewChannel(ctx context.Context, userID, chatID uuid.UUID) (*models.ChatDetail, error) {
	return uc.repo.PreviewChannel(ctx, userID, chatID)
}

func (uc *ChatUsecaseImpl) SubscribeChannel(ctx context.Context, userID, chatID uuid.UUID) (*models.ChatDetail, error) {
	return uc.repo.SubscribeChannel(ctx, userID, chatID)
}
