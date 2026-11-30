package chat

import (
	"context"

	"github.com/go-park-mail-ru/2026_2_se7en/internal/messenger/models"
	"github.com/google/uuid"
)

func (uc *ChatUsecaseImpl) CreateChannel(ctx context.Context, userID uuid.UUID, name string, description *string) (*models.ChatDetail, error) {
	return uc.repo.CreateChannel(ctx, userID, name, description)
}

func (uc *ChatUsecaseImpl) AdvanceChannelRead(ctx context.Context, userID, chatID, messageID uuid.UUID) (bool, error) {
	return uc.repo.AdvanceChannelRead(ctx, userID, chatID, messageID)
}
