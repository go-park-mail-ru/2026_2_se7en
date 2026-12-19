package register

import (
	"context"
	"github.com/go-park-mail-ru/2026_2_se7en/internal/auth/models"
	"github.com/google/uuid"
)

type RegisterUsecase interface {
	Begin(context.Context, *models.User, string) (*models.RegistrationChallenge, error)
	Resend(context.Context, uuid.UUID) (*models.RegistrationChallenge, error)
	Verify(context.Context, uuid.UUID, string) (*models.UserWithSession, error)
}
