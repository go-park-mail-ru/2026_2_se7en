package localfile

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"math"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/go-park-mail-ru/2026_2_se7en/internal/infrastructure/http/observability/logger"
	models "github.com/go-park-mail-ru/2026_2_se7en/internal/media/model"
	"github.com/google/uuid"
)

type LocalFileRepositoryImpl struct {
	log  *slog.Logger
	root string
}

func NewLocalFileRepository(root string, baseLog *slog.Logger) *LocalFileRepositoryImpl {
	return &LocalFileRepositoryImpl{
		log:  logger.Scope(baseLog, logger.LayerRepository, logger.ModuleFile),
		root: root,
	}
}

func (r *LocalFileRepositoryImpl) Save(ctx context.Context, upload *models.FileUpload, folder string, extension string) (string, string, int64, error) {
	if err := ctx.Err(); err != nil {
		return "", "", 0, err
	}
	if upload == nil || upload.Reader == nil || upload.Size <= 0 || upload.Size == math.MaxInt64 {
		return "", "", 0, models.ErrInvalidFile
	}
	if !validFolder(folder) || !validExtension(extension) {
		return "", "", 0, models.ErrInvalidFile
	}

	directory := filepath.Join(r.root, folder)
	if err := os.MkdirAll(directory, 0755); err != nil {
		r.log.ErrorContext(ctx, "Save mkdir failed", logger.Error(err))
		return "", "", 0, err
	}

	temp, err := os.CreateTemp(directory, ".upload-*")
	if err != nil {
		r.log.ErrorContext(ctx, "Save create temp failed", logger.Error(err))
		return "", "", 0, err
	}
	tempName := temp.Name()
	defer os.Remove(tempName)

	reader := &contextReader{
		ctx:    ctx,
		reader: upload.Reader,
	}
	written, copyErr := io.Copy(temp, io.LimitReader(reader, upload.Size+1))
	closeErr := temp.Close()

	if copyErr != nil {
		r.log.ErrorContext(ctx, "Save copy failed", logger.Error(copyErr))
		return "", "", 0, copyErr
	}
	if closeErr != nil {
		r.log.ErrorContext(ctx, "Save close failed", logger.Error(closeErr))
		return "", "", 0, closeErr
	}
	if written != upload.Size {
		return "", "", 0, models.ErrInvalidFile
	}
	if err := ctx.Err(); err != nil {
		return "", "", 0, err
	}

	filename := uuid.NewString() + extension
	destination := filepath.Join(directory, filename)
	if err := os.Rename(tempName, destination); err != nil {
		r.log.ErrorContext(ctx, "Save rename failed", logger.Error(err))
		return "", "", 0, err
	}

	url := "/uploads/" + folder + "/" + filename
	return url, filename, written, nil
}

func (r *LocalFileRepositoryImpl) Size(ctx context.Context, url string) (int64, error) {
	if err := ctx.Err(); err != nil {
		return 0, err
	}

	filename, err := r.resolve(url)
	if err != nil {
		return 0, err
	}

	info, err := os.Stat(filename)
	if err != nil {
		return 0, err
	}
	if !info.Mode().IsRegular() {
		return 0, models.ErrInvalidFile
	}
	return info.Size(), nil
}

func (r *LocalFileRepositoryImpl) Read(ctx context.Context, url string) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	filename, err := r.resolve(url)
	if err != nil {
		return nil, err
	}

	file, err := os.Open(filename)
	if err != nil {
		return nil, err
	}
	defer file.Close()

	info, err := file.Stat()
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, models.ErrInvalidFile
	}
	if info.Size() > models.MaxAvatarSize {
		return nil, models.ErrFileTooLarge
	}

	content, err := io.ReadAll(io.LimitReader(&contextReader{ctx: ctx, reader: file}, models.MaxAvatarSize+1))
	if err != nil {
		return nil, err
	}
	if int64(len(content)) > models.MaxAvatarSize {
		return nil, models.ErrFileTooLarge
	}
	return content, nil
}

func (r *LocalFileRepositoryImpl) Remove(ctx context.Context, url string) error {
	if err := ctx.Err(); err != nil {
		return err
	}

	filename, err := r.resolve(url)
	if err != nil {
		return err
	}

	err = os.Remove(filename)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		r.log.ErrorContext(ctx, "Remove failed", logger.Error(err))
	}
	return err
}

func (r *LocalFileRepositoryImpl) resolve(url string) (string, error) {
	if !strings.HasPrefix(url, "/uploads/") {
		return "", models.ErrInvalidFile
	}

	relative := strings.TrimPrefix(url, "/uploads/")
	if relative == "" || strings.Contains(relative, "\\") || path.Clean(relative) != relative || !filepath.IsLocal(filepath.FromSlash(relative)) {
		return "", models.ErrInvalidFile
	}

	return filepath.Join(r.root, filepath.FromSlash(relative)), nil
}

func validFolder(folder string) bool {
	if folder == "" {
		return false
	}
	for _, char := range folder {
		if (char >= 'a' && char <= 'z') || (char >= 'A' && char <= 'Z') || (char >= '0' && char <= '9') || char == '-' || char == '_' {
			continue
		}
		return false
	}
	return true
}

func validExtension(extension string) bool {
	if len(extension) < 2 || len(extension) > 10 || extension[0] != '.' {
		return false
	}
	for _, char := range extension[1:] {
		if (char >= 'a' && char <= 'z') || (char >= 'A' && char <= 'Z') || (char >= '0' && char <= '9') {
			continue
		}
		return false
	}
	return true
}

type contextReader struct {
	ctx    context.Context
	reader io.Reader
}

func (r *contextReader) Read(buffer []byte) (int, error) {
	if err := r.ctx.Err(); err != nil {
		return 0, err
	}
	return r.reader.Read(buffer)
}
