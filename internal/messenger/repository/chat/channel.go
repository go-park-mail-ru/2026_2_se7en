package chat

import (
	"context"

	"github.com/go-park-mail-ru/2026_2_se7en/internal/messenger/models"
	"github.com/google/uuid"
)

func (r *ChatRepositoryImpl) CreateChannel(ctx context.Context, userID uuid.UUID, name string, description *string) (*models.ChatDetail, error) {
	return r.createCommunity(ctx, userID, name, description, nil, models.ChatTypeChannel)
}
