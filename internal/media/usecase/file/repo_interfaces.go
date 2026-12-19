package file

import (
	"context"

	models "github.com/go-park-mail-ru/2026_2_se7en/internal/media/model"
	"github.com/google/uuid"
)

type FileRepository interface {
	Create(ctx context.Context, url string, filename string, mimeType string) (*models.File, error)
	GetByID(ctx context.Context, id uuid.UUID) (*models.File, error)
	GetByIDs(ctx context.Context, ids []uuid.UUID) ([]*models.File, error)
	Delete(ctx context.Context, id uuid.UUID) (bool, error)
}

type FileStorageRepository interface {
	Save(ctx context.Context, upload *models.FileUpload, folder string, extension string) (url string, filename string, size int64, err error)
	Read(ctx context.Context, url string) ([]byte, error)
	Size(ctx context.Context, url string) (int64, error)
	Remove(ctx context.Context, url string) error
}
