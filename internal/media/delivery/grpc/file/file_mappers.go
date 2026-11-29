package file

import (
	models "github.com/go-park-mail-ru/2026_2_se7en/internal/media/model"
	mediav1 "github.com/go-park-mail-ru/2026_2_se7en/proto/media/v1"
	"google.golang.org/protobuf/types/known/timestamppb"
)

func ModelToFileMetadata(file *models.File) *mediav1.FileMetadata {
	if file == nil {
		return nil
	}
	return &mediav1.FileMetadata{
		FileId:      file.ID.String(),
		Url:         file.URL,
		Filename:    file.Filename,
		ContentType: file.Type,
		SizeBytes:   file.SizeBytes,
		CreatedAt:   timestamppb.New(file.CreatedAt),
	}
}
