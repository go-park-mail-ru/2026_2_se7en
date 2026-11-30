package session

import (
	"context"

	"github.com/go-park-mail-ru/2026_2_se7en/internal/auth/models"
	"github.com/google/uuid"
)

type SessionUsecase interface {
	CheckSession(ctx context.Context, sessionID uuid.UUID, extendTTL bool) (*models.SessionUser, error)
}
