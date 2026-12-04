package profile

import (
	"context"

	"github.com/go-park-mail-ru/2026_2_se7en/internal/auth/models"
	"github.com/google/uuid"
)

type FileClient interface {
	UploadAvatar(ctx context.Context, upload *models.FileUpload) (*models.File, error)
	GetAvatarContent(ctx context.Context, id uuid.UUID) (*models.AvatarContent, error)
	GetFiles(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]*models.File, error)
	DeleteFile(ctx context.Context, id uuid.UUID) error
}
