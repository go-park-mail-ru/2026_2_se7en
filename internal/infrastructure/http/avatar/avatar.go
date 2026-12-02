package avatar

import (
	"errors"
	"io"
	"net/http"
)

const (
	MaxAvatarSize        = 5 * 1024 * 1024
	MaxMultipartOverhead = 1 * 1024 * 1024
)

type Upload struct {
	Reader      io.Reader
	Filename    string
	Size        int64
	ContentType string
}

func Extract(w http.ResponseWriter, r *http.Request) (*Upload, func(), error) {
	r.Body = http.MaxBytesReader(w, r.Body, MaxAvatarSize+MaxMultipartOverhead)
	if err := r.ParseMultipartForm(MaxAvatarSize + 1); err != nil {
		if r.MultipartForm != nil {
			_ = r.MultipartForm.RemoveAll()
		}
		return nil, nil, err
	}

	file, header, err := r.FormFile("file")
	if err != nil {
		if r.MultipartForm != nil {
			_ = r.MultipartForm.RemoveAll()
		}
		return nil, nil, err
	}

	cleanup := func() {
		_ = file.Close()
		if r.MultipartForm != nil {
			_ = r.MultipartForm.RemoveAll()
		}
	}

	if header.Size < 0 || header.Size > MaxAvatarSize {
		cleanup()
		return nil, nil, errors.New("file too large")
	}

	buffer := make([]byte, 512)
	n, err := file.Read(buffer)
	if err != nil && !errors.Is(err, io.EOF) {
		cleanup()
		return nil, nil, err
	}
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		cleanup()
		return nil, nil, err
	}

	contentType := http.DetectContentType(buffer[:n])
	switch contentType {
	case "image/jpeg", "image/png", "image/webp":
	default:
		cleanup()
		return nil, nil, errors.New("invalid avatar type")
	}

	return &Upload{
		Reader:      file,
		Filename:    header.Filename,
		Size:        header.Size,
		ContentType: contentType,
	}, cleanup, nil
}
