package profile

import (
	"context"

	"github.com/go-park-mail-ru/2026_2_se7en/internal/auth/models"
	usecaseprofile "github.com/go-park-mail-ru/2026_2_se7en/internal/auth/usecase/profile"
	"github.com/google/uuid"
)

type ProfileUsecase interface {
	GetProfile(ctx context.Context, userID uuid.UUID) (*models.User, *models.Profile, error)
	GetAvatarContent(ctx context.Context, userID uuid.UUID) (*models.AvatarContent, error)
	UpdateProfile(ctx context.Context, userID uuid.UUID, params usecaseprofile.UpdateParams) error
	UploadAvatar(ctx context.Context, userID uuid.UUID, file *models.FileUpload) (*models.File, error)
}
