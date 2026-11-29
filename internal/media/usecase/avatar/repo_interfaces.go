package avatar

import (
	"context"

	models "github.com/go-park-mail-ru/2026_2_se7en/internal/media/model"
)

type FileUsecase interface {
	Upload(ctx context.Context, upload *models.FileUpload, folder string, extension string) (*models.File, error)
}
