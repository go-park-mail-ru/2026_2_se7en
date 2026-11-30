package session

import (
	"context"
	"time"

	"github.com/go-park-mail-ru/2026_2_se7en/internal/auth/models"
	"github.com/google/uuid"
)

type Usecase struct {
	sessionRepo SessionRepository
}

func NewUsecase(sessionRepo SessionRepository) *Usecase {
	return &Usecase{
		sessionRepo: sessionRepo,
	}
}

func (uc *Usecase) CheckSession(ctx context.Context, sessionID uuid.UUID, extendTTL bool) (*models.SessionUser, error) {
	var newExpiresAt time.Time

	if extendTTL {
		newExpiresAt = time.Now().UTC().Add(models.SessionTTL)
	}

	return uc.sessionRepo.CheckSession(ctx, sessionID, extendTTL, newExpiresAt)
}
