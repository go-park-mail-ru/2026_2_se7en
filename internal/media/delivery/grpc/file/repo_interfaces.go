package file

import (
	"context"

	models "github.com/go-park-mail-ru/2026_2_se7en/internal/media/model"
	"github.com/google/uuid"
)

type AvatarUsecase interface {
	UploadAvatar(ctx context.Context, upload *models.FileUpload) (*models.File, error)
}

type FileUsecase interface {
	GetAvatarContent(ctx context.Context, id uuid.UUID) (*models.AvatarContent, error)
	GetFiles(ctx context.Context, ids []uuid.UUID) ([]*models.File, error)
	DeleteFile(ctx context.Context, id uuid.UUID) (bool, error)
}
