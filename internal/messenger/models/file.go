package models

import (
	"io"
	"time"

	"github.com/google/uuid"
)

type FileUpload struct {
	Reader      io.Reader
	Filename    string
	Size        int64
	ContentType string
}

type File struct {
	ID        uuid.UUID
	URL       string
	Filename  string
	Type      string
	SizeBytes int64
	CreatedAt time.Time
}

type AvatarContent struct {
	Type    string
	Content []byte
}
