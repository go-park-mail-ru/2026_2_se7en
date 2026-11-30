package chat

import (
	"context"

	"github.com/go-park-mail-ru/2026_2_se7en/internal/messenger/models"
	"github.com/google/uuid"
)

func (uc *ChatUsecaseImpl) CreateChannel(ctx context.Context, userID uuid.UUID, name string, description *string) (*models.ChatDetail, error) {
	return uc.repo.CreateChannel(ctx, userID, name, description)
}
