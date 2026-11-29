package file

import (
	"context"
	"errors"
	"log/slog"

	"github.com/go-park-mail-ru/2026_2_se7en/internal/apperrors"
	"github.com/go-park-mail-ru/2026_2_se7en/internal/infrastructure/http/observability/logger"
	"github.com/go-park-mail-ru/2026_2_se7en/internal/infrastructure/postgres"
	models "github.com/go-park-mail-ru/2026_2_se7en/internal/media/model"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

type FileRepositoryImpl struct {
	log  *slog.Logger
	pool postgres.DBPool
}

func NewFileRepository(pool postgres.DBPool, baseLog *slog.Logger) *FileRepositoryImpl {
	return &FileRepositoryImpl{
		log:  logger.Scope(baseLog, logger.LayerRepository, logger.ModuleFile),
		pool: pool,
	}
}

func (r *FileRepositoryImpl) Create(ctx context.Context, url string, filename string, mimeType string) (*models.File, error) {
	const query = `
		INSERT INTO file (url, filename, type)
		VALUES ($1, $2, $3)
		RETURNING id, url, filename, type, created_at, updated_at
	`

	var db FileDB
	err := r.pool.QueryRow(ctx, query, url, filename, mimeType).Scan(&db.ID, &db.URL, &db.Filename, &db.Type, &db.CreatedAt, &db.UpdatedAt)
	if err != nil {
		r.log.ErrorContext(ctx, "Create failed", logger.Error(err))
		return nil, apperrors.WrapDatabase(err)
	}

	return FileDBToModel(&db), nil
}

func (r *FileRepositoryImpl) GetByID(ctx context.Context, id uuid.UUID) (*models.File, error) {
	const query = `
		SELECT id, url, filename, type, created_at, updated_at
		FROM file
		WHERE id = $1
	`

	var db FileDB
	err := r.pool.QueryRow(ctx, query, id).Scan(&db.ID, &db.URL, &db.Filename, &db.Type, &db.CreatedAt, &db.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		r.log.ErrorContext(ctx, "GetByID failed", logger.Error(err))
		return nil, apperrors.WrapDatabase(err)
	}

	return FileDBToModel(&db), nil
}

func (r *FileRepositoryImpl) GetByIDs(ctx context.Context, ids []uuid.UUID) ([]*models.File, error) {
	if len(ids) == 0 {
		return []*models.File{}, nil
	}

	const query = `
		SELECT id, url, filename, type, created_at, updated_at
		FROM file
		WHERE id = ANY($1::uuid[])
	`

	rows, err := r.pool.Query(ctx, query, ids)
	if err != nil {
		r.log.ErrorContext(ctx, "GetByIDs failed", logger.Error(err))
		return nil, apperrors.WrapDatabase(err)
	}
	defer rows.Close()

	files := make([]*models.File, 0, len(ids))
	for rows.Next() {
		var db FileDB
		if err := rows.Scan(&db.ID, &db.URL, &db.Filename, &db.Type, &db.CreatedAt, &db.UpdatedAt); err != nil {
			r.log.ErrorContext(ctx, "GetByIDs scan failed", logger.Error(err))
			return nil, apperrors.WrapDatabase(err)
		}
		files = append(files, FileDBToModel(&db))
	}

	if err := rows.Err(); err != nil {
		r.log.ErrorContext(ctx, "GetByIDs rows failed", logger.Error(err))
		return nil, apperrors.WrapDatabase(err)
	}

	return files, nil
}

func (r *FileRepositoryImpl) Delete(ctx context.Context, id uuid.UUID) (bool, error) {
	const query = `DELETE FROM file WHERE id = $1`

	tag, err := r.pool.Exec(ctx, query, id)
	if err != nil {
		r.log.ErrorContext(ctx, "Delete failed", logger.Error(err))
		return false, apperrors.WrapDatabase(err)
	}
	return tag.RowsAffected() > 0, nil
}
