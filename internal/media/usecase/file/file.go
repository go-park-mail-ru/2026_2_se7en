package file

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"time"

	"github.com/go-park-mail-ru/2026_2_se7en/internal/infrastructure/http/observability/logger"
	models "github.com/go-park-mail-ru/2026_2_se7en/internal/media/model"
	"github.com/google/uuid"
)

type FileUsecaseImpl struct {
	log         *slog.Logger
	fileRepo    FileRepository
	storageRepo FileStorageRepository
}

func NewFileUsecase(fileRepo FileRepository, storageRepo FileStorageRepository, baseLog *slog.Logger) *FileUsecaseImpl {
	return &FileUsecaseImpl{
		log:         logger.Scope(baseLog, logger.LayerUsecase, logger.ModuleFile),
		fileRepo:    fileRepo,
		storageRepo: storageRepo,
	}
}

func (uc *FileUsecaseImpl) Upload(ctx context.Context, upload *models.FileUpload, folder string, extension string) (*models.File, error) {
	if upload == nil || upload.Reader == nil || upload.Size <= 0 || upload.ContentType == "" {
		return nil, models.ErrInvalidFile
	}

	url, filename, size, err := uc.storageRepo.Save(ctx, upload, folder, extension)
	if err != nil {
		uc.log.ErrorContext(ctx, "Upload save failed", logger.Error(err))
		return nil, err
	}

	file, err := uc.fileRepo.Create(ctx, url, filename, upload.ContentType)
	if err == nil && file == nil {
		err = errors.New("file repository returned no file")
	}
	if err != nil {
		cleanupCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()

		if cleanupErr := uc.storageRepo.Remove(cleanupCtx, url); cleanupErr != nil {
			uc.log.ErrorContext(ctx, "Upload cleanup failed", logger.Error(cleanupErr))
		}
		uc.log.ErrorContext(ctx, "Upload create failed", logger.Error(err))
		return nil, err
	}

	file.SizeBytes = size
	return file, nil
}

func (uc *FileUsecaseImpl) GetFiles(ctx context.Context, ids []uuid.UUID) ([]*models.File, error) {
	files, err := uc.fileRepo.GetByIDs(ctx, ids)
	if err != nil {
		return nil, err
	}

	for _, file := range files {
		size, err := uc.storageRepo.Size(ctx, file.URL)
		if err != nil {
			uc.log.ErrorContext(ctx, "GetFiles size failed", logger.Error(err))
			return nil, err
		}
		file.SizeBytes = size
	}

	return files, nil
}

func (uc *FileUsecaseImpl) GetAvatarContent(ctx context.Context, id uuid.UUID) (*models.AvatarContent, error) {
	file, err := uc.fileRepo.GetByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if file == nil {
		return nil, models.ErrFileNotFound
	}
	if !strings.HasPrefix(file.URL, "/uploads/avatars/") {
		return nil, models.ErrInvalidFile
	}

	switch file.Type {
	case "image/jpeg", "image/png", "image/webp":
	default:
		return nil, models.ErrInvalidFile
	}

	content, err := uc.storageRepo.Read(ctx, file.URL)
	if err != nil {
		uc.log.ErrorContext(ctx, "GetAvatarContent read failed", logger.Error(err))
		return nil, err
	}

	return &models.AvatarContent{Type: file.Type, Content: content}, nil
}

func (uc *FileUsecaseImpl) DeleteFile(ctx context.Context, id uuid.UUID) (bool, error) {
	file, err := uc.fileRepo.GetByID(ctx, id)
	if err != nil {
		return false, err
	}
	if file == nil {
		return false, nil
	}

	if err := uc.storageRepo.Remove(ctx, file.URL); err != nil {
		uc.log.ErrorContext(ctx, "DeleteFile remove failed", logger.Error(err))
		return false, err
	}

	deleted, err := uc.fileRepo.Delete(ctx, id)
	if err != nil {
		uc.log.ErrorContext(ctx, "DeleteFile database delete failed", logger.Error(err))
		return false, err
	}
	return deleted, nil
}
