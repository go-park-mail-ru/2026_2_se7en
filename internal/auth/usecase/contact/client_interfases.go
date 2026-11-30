package contact

import (
	"context"

	"github.com/go-park-mail-ru/2026_2_se7en/internal/auth/models"
	"github.com/google/uuid"
)

type FileClient interface {
	GetFiles(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]*models.File, error)
}

type OnlineStatusClient interface {
	GetOnlineStatus(ctx context.Context, userIDs []uuid.UUID) (map[uuid.UUID]bool, error)
}
