package file

import (
	"context"
	"log/slog"

	"github.com/go-park-mail-ru/2026_2_se7en/internal/apperrors"
	"github.com/go-park-mail-ru/2026_2_se7en/internal/infrastructure/http/observability/logger"
	"github.com/go-park-mail-ru/2026_2_se7en/internal/infrastructure/postgres"
	"github.com/go-park-mail-ru/2026_2_se7en/internal/infrastructure/tx"
	models "github.com/go-park-mail-ru/2026_2_se7en/internal/media/model"
	"github.com/jackc/pgx/v5"
)

type FileRepositoryImpl struct {
	log *slog.Logger

	pool postgres.DBPool
}

func NewFileRepository(pool postgres.DBPool, baseLog *slog.Logger) *FileRepositoryImpl {
	return &FileRepositoryImpl{
		log:  logger.Scope(baseLog, logger.LayerRepository, logger.ModuleFile),
		pool: pool}
}

func (r *FileRepositoryImpl) Create(ctx context.Context, url, filename, mimeType string) (*models.File, error) {
	r.log.DebugContext(ctx, "database operation", logger.KeyOperation, "Create")

	const query = `insert into file (url, filename, type) values ($1, $2, $3) returning id, url, filename, type, created_at, updated_at`
	var db FileDB

	executor := r.getExecutor(ctx)
	err := executor.QueryRow(ctx, query, url, filename, mimeType).Scan(&db.ID, &db.URL, &db.Filename, &db.Type, &db.CreatedAt, &db.UpdatedAt)
	if err != nil {
		r.log.ErrorContext(ctx, "Create failed", logger.Error(err))

		return nil, apperrors.WrapDatabase(err)
	}
	return FileDBToModel(&db), nil
}

func (r *FileRepositoryImpl) getExecutor(ctx context.Context) interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
} {
	if transaction, ok := tx.FromContext(ctx); ok {
		return transaction
	}
	return r.pool
}
