package models

import (
	"io"
	"time"

	"github.com/google/uuid"
)

const MaxAvatarSize = 5 * 1024 * 1024

type File struct {
	ID        uuid.UUID
	URL       string
	Filename  string
	Type      string
	SizeBytes int64
	CreatedAt time.Time
	UpdatedAt time.Time
}

type AvatarContent struct {
	Type    string
	Content []byte
}

type FileUpload struct {
	Reader      io.Reader
	Filename    string
	Size        int64
	ContentType string
}
