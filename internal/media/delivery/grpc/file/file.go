package file

import (
	"bytes"
	"context"
	"errors"
	"github.com/go-park-mail-ru/2026_2_se7en/internal/infrastructure/postgres"
	"log/slog"

	"github.com/go-park-mail-ru/2026_2_se7en/internal/infrastructure/grpc/grpcerrors"
	"github.com/go-park-mail-ru/2026_2_se7en/internal/infrastructure/http/observability/logger"
	models "github.com/go-park-mail-ru/2026_2_se7en/internal/media/model"
	mediav1 "github.com/go-park-mail-ru/2026_2_se7en/proto/media/v1"
	"github.com/google/uuid"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type FileDeliveryGrpcImpl struct {
	mediav1.UnimplementedFileServiceServer

	log            *slog.Logger
	avatar         AvatarUsecase
	files          FileUsecase
	attachments    string
	attachmentDB   postgres.DBPool
	transcriptions transcriptionQueue
}

func NewFileDeliveryGrpcImpl(avatar AvatarUsecase, files FileUsecase, baseLog *slog.Logger) *FileDeliveryGrpcImpl {
	return &FileDeliveryGrpcImpl{
		log:    logger.Scope(baseLog, logger.LayerDelivery, logger.ModuleFile),
		avatar: avatar,
		files:  files,
	}
}

func (d *FileDeliveryGrpcImpl) UploadAvatar(ctx context.Context, request *mediav1.UploadAvatarRequest) (*mediav1.UploadAvatarResponse, error) {
	if request == nil {
		return nil, status.Error(codes.InvalidArgument, "request is required")
	}
	if len(request.GetContent()) == 0 {
		return nil, status.Error(codes.InvalidArgument, "avatar content is required")
	}
	if len(request.GetContent()) > models.MaxAvatarSize {
		return nil, status.Error(codes.InvalidArgument, "avatar is too large")
	}

	upload := &models.FileUpload{
		Reader:      bytes.NewReader(request.GetContent()),
		Filename:    request.GetFilename(),
		Size:        int64(len(request.GetContent())),
		ContentType: request.GetContentType(),
	}
	file, err := d.avatar.UploadAvatar(ctx, upload)
	if err != nil {
		switch {
		case errors.Is(err, models.ErrInvalidAvatar),
			errors.Is(err, models.ErrInvalidFile),
			errors.Is(err, models.ErrFileTooLarge):
			return nil, grpcerrors.ToStatus(err, "could not upload avatar",
				grpcerrors.Rule{Target: models.ErrInvalidAvatar, Code: codes.InvalidArgument, Message: models.ErrInvalidAvatar.Error()},
				grpcerrors.Rule{Target: models.ErrInvalidFile, Code: codes.InvalidArgument, Message: models.ErrInvalidFile.Error()},
				grpcerrors.Rule{Target: models.ErrFileTooLarge, Code: codes.InvalidArgument, Message: models.ErrFileTooLarge.Error()},
			)
		default:
			d.log.ErrorContext(ctx, "UploadAvatar failed", logger.Error(err))
			return nil, grpcerrors.ToStatus(err, "could not upload avatar")
		}
	}

	return &mediav1.UploadAvatarResponse{
		File: ModelToFileMetadata(file),
	}, nil
}

func (d *FileDeliveryGrpcImpl) GetAvatarContent(ctx context.Context, request *mediav1.GetAvatarContentRequest) (*mediav1.GetAvatarContentResponse, error) {
	if request == nil {
		return nil, status.Error(codes.InvalidArgument, "request is required")
	}

	id, err := uuid.Parse(request.GetFileId())
	if err != nil || id == uuid.Nil {
		return nil, status.Error(codes.InvalidArgument, "file_id must be a UUID")
	}

	content, err := d.files.GetAvatarContent(ctx, id)
	if err != nil {
		if errors.Is(err, models.ErrFileNotFound) {
			return nil, status.Error(codes.NotFound, "avatar not found")
		}
		if errors.Is(err, models.ErrInvalidFile) || errors.Is(err, models.ErrFileTooLarge) {
			return nil, status.Error(codes.FailedPrecondition, "stored avatar is invalid")
		}
		d.log.ErrorContext(ctx, "GetAvatarContent failed", logger.Error(err))
		return nil, grpcerrors.ToStatus(err, "could not get avatar content")
	}

	return &mediav1.GetAvatarContentResponse{
		ContentType: content.Type,
		Content:     content.Content,
	}, nil
}

func (d *FileDeliveryGrpcImpl) GetFiles(ctx context.Context, request *mediav1.BatchGetFilesRequest) (*mediav1.BatchGetFilesResponse, error) {
	if request == nil {
		return nil, status.Error(codes.InvalidArgument, "request is required")
	}
	if len(request.GetFileIds()) > 100 {
		return nil, status.Error(codes.InvalidArgument, "too many file_ids")
	}

	ids := make([]uuid.UUID, 0, len(request.GetFileIds()))
	for _, rawID := range request.GetFileIds() {
		id, err := uuid.Parse(rawID)
		if err != nil {
			return nil, status.Error(codes.InvalidArgument, "file_id must be a UUID")
		}
		ids = append(ids, id)
	}

	files, err := d.files.GetFiles(ctx, ids)
	if err != nil {
		d.log.ErrorContext(ctx, "GetFiles failed", logger.Error(err))
		return nil, grpcerrors.ToStatus(err, "could not get files")
	}

	response := &mediav1.BatchGetFilesResponse{
		Files: make([]*mediav1.FileMetadata, 0, len(files)),
	}
	for _, file := range files {
		response.Files = append(response.Files, ModelToFileMetadata(file))
	}
	return response, nil
}

func (d *FileDeliveryGrpcImpl) DeleteFile(ctx context.Context, request *mediav1.DeleteFileRequest) (*mediav1.DeleteFileResponse, error) {
	if request == nil {
		return nil, status.Error(codes.InvalidArgument, "request is required")
	}

	id, err := uuid.Parse(request.GetFileId())
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, "file_id must be a UUID")
	}

	deleted, err := d.files.DeleteFile(ctx, id)
	if err != nil {
		d.log.ErrorContext(ctx, "DeleteFile failed", logger.Error(err))
		return nil, grpcerrors.ToStatus(err, "could not delete file")
	}
	return &mediav1.DeleteFileResponse{
		Deleted: deleted,
	}, nil
}
