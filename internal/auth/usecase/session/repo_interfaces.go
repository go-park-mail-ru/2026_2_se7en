package session

import (
	"context"
	"time"

	"github.com/go-park-mail-ru/2026_2_se7en/internal/auth/models"
	"github.com/google/uuid"
)

type SessionRepository interface {
	CheckSession(ctx context.Context, sessionID uuid.UUID, extendTTL bool, newExpiresAt time.Time) (*models.SessionUser, error)
}
