package file

import (
	"errors"

	"github.com/go-park-mail-ru/2026_2_se7en/internal/messenger/models"
	mediav1 "github.com/go-park-mail-ru/2026_2_se7en/proto/media/v1"
	"github.com/google/uuid"
)

func FileMetadataToModel(metadata *mediav1.FileMetadata) (*models.File, error) {
	if metadata == nil {
		return nil, errors.New("file metadata is nil")
	}

	id, err := uuid.Parse(metadata.GetFileId())
	if err != nil {
		return nil, err
	}

	file := &models.File{
		ID:        id,
		URL:       metadata.GetUrl(),
		Filename:  metadata.GetFilename(),
		Type:      metadata.GetContentType(),
		SizeBytes: metadata.GetSizeBytes(),
	}
	if metadata.GetCreatedAt() != nil {
		file.CreatedAt = metadata.GetCreatedAt().AsTime()
	}

	return file, nil
}
