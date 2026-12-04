package file

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"time"

	"github.com/go-park-mail-ru/2026_2_se7en/internal/infrastructure/http/observability/logger"
	"github.com/go-park-mail-ru/2026_2_se7en/internal/messenger/models"
	mediav1 "github.com/go-park-mail-ru/2026_2_se7en/proto/media/v1"
	"github.com/google/uuid"
	"google.golang.org/grpc"
)

const (
	maxAvatarSize = 5 * 1024 * 1024
	maxFileIDs    = 100
	callTimeout   = 5 * time.Second
)

type FileClientImpl struct {
	log    *slog.Logger
	client mediav1.FileServiceClient
}

func NewFileClient(connection grpc.ClientConnInterface, baseLog *slog.Logger) *FileClientImpl {
	return &FileClientImpl{
		log:    logger.Scope(baseLog, logger.LayerClient, logger.ModuleFile),
		client: mediav1.NewFileServiceClient(connection),
	}
}

func (c *FileClientImpl) UploadAvatar(ctx context.Context, upload *models.FileUpload) (*models.File, error) {
	if upload == nil || upload.Reader == nil {
		return nil, errors.New("avatar file is required")
	}
	if upload.Size < 0 || upload.Size > maxAvatarSize {
		return nil, errors.New("file too large")
	}

	content, err := io.ReadAll(io.LimitReader(upload.Reader, maxAvatarSize+1))
	if err != nil {
		return nil, err
	}
	if len(content) == 0 || len(content) > maxAvatarSize {
		return nil, errors.New("invalid avatar size")
	}

	callCtx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()

	response, err := c.client.UploadAvatar(
		callCtx,
		&mediav1.UploadAvatarRequest{
			Filename:    upload.Filename,
			ContentType: upload.ContentType,
			Content:     content,
		},
		grpc.MaxCallSendMsgSize(6*1024*1024),
	)
	if err != nil {
		c.log.ErrorContext(ctx, "UploadAvatar failed", logger.Error(err))
		return nil, err
	}
	if response == nil || response.GetFile() == nil {
		return nil, errors.New("file service returned no file")
	}

	return FileMetadataToModel(response.GetFile())
}

func (c *FileClientImpl) GetFiles(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]*models.File, error) {
	files := make(map[uuid.UUID]*models.File, len(ids))
	if len(ids) == 0 {
		return files, nil
	}
	if len(ids) > maxFileIDs {
		return nil, errors.New("too many file IDs")
	}

	rawIDs := make([]string, 0, len(ids))
	for _, id := range ids {
		rawIDs = append(rawIDs, id.String())
	}

	callCtx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()

	response, err := c.client.GetFiles(
		callCtx,
		&mediav1.BatchGetFilesRequest{
			FileIds: rawIDs,
		},
	)
	if err != nil {
		c.log.ErrorContext(ctx, "GetFiles failed", logger.Error(err))
		return nil, err
	}
	if response == nil {
		return nil, errors.New("file service returned no response")
	}

	for _, metadata := range response.GetFiles() {
		result, err := FileMetadataToModel(metadata)
		if err != nil {
			return nil, err
		}
		files[result.ID] = result
	}

	return files, nil
}

func (c *FileClientImpl) GetAvatarContent(ctx context.Context, id uuid.UUID) (*models.AvatarContent, error) {
	callCtx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()

	response, err := c.client.GetAvatarContent(
		callCtx,
		&mediav1.GetAvatarContentRequest{FileId: id.String()},
		grpc.MaxCallRecvMsgSize(6*1024*1024),
	)
	if err != nil {
		c.log.ErrorContext(ctx, "GetAvatarContent failed", logger.Error(err))
		return nil, err
	}
	if response == nil || len(response.GetContent()) == 0 || len(response.GetContent()) > maxAvatarSize {
		return nil, errors.New("file service returned invalid avatar content")
	}

	return &models.AvatarContent{Type: response.GetContentType(), Content: response.GetContent()}, nil
}

func (c *FileClientImpl) DeleteFile(ctx context.Context, id uuid.UUID) error {
	callCtx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()

	_, err := c.client.DeleteFile(
		callCtx,
		&mediav1.DeleteFileRequest{
			FileId: id.String(),
		},
	)
	if err != nil {
		c.log.ErrorContext(ctx, "DeleteFile failed", logger.Error(err))
	}
	return err
}
