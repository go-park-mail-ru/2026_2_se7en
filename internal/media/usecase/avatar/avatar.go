package avatar

import (
	"bufio"
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"

	"github.com/go-park-mail-ru/2026_2_se7en/internal/infrastructure/http/observability/logger"
	models "github.com/go-park-mail-ru/2026_2_se7en/internal/media/model"
)

type AvatarUsecaseImpl struct {
	log   *slog.Logger
	files FileUsecase
}

func NewAvatarUsecase(files FileUsecase, baseLog *slog.Logger) *AvatarUsecaseImpl {
	return &AvatarUsecaseImpl{
		log:   logger.Scope(baseLog, logger.LayerUsecase, logger.ModuleFile),
		files: files,
	}
}

func (uc *AvatarUsecaseImpl) UploadAvatar(ctx context.Context, upload *models.FileUpload) (*models.File, error) {
	if upload == nil || upload.Reader == nil || upload.Size <= 0 {
		return nil, models.ErrInvalidAvatar
	}
	if upload.Size > models.MaxAvatarSize {
		return nil, models.ErrFileTooLarge
	}

	buffered := bufio.NewReader(upload.Reader)
	sample, err := buffered.Peek(512)
	if err != nil && !errors.Is(err, io.EOF) {
		return nil, err
	}

	detectedType := http.DetectContentType(sample)
	if detectedType != upload.ContentType {
		return nil, models.ErrInvalidAvatar
	}

	var extension string
	switch detectedType {
	case "image/jpeg":
		extension = ".jpg"
	case "image/png":
		extension = ".png"
	case "image/webp":
		extension = ".webp"
	default:
		return nil, models.ErrInvalidAvatar
	}

	validated := *upload
	validated.Reader = buffered

	file, err := uc.files.Upload(ctx, &validated, "avatars", extension)
	if err != nil {
		uc.log.ErrorContext(ctx, "UploadAvatar failed", logger.Error(err))
		return nil, err
	}
	return file, nil
}
