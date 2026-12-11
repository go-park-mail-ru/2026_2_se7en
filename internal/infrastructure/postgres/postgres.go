package postgres

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/go-park-mail-ru/2026_2_se7en/internal/infrastructure/http/observability/logger"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

var ErrDatabaseURLMissing = errors.New("DATABASE_URL is empty")

type DBPool interface {
	Exec(ctx context.Context, sql string, arguments ...interface{}) (pgconn.CommandTag, error)
	Query(ctx context.Context, sql string, args ...interface{}) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...interface{}) pgx.Row
	Begin(ctx context.Context) (pgx.Tx, error)
}

type DB struct {
	log *slog.Logger

	pool *pgxpool.Pool
}

func (db *DB) Pool() DBPool {
	return db
}

func Connect(ctx context.Context, connString string, baseLog *slog.Logger) (*DB, error) {
	log := logger.Scope(baseLog, logger.LayerStorage, logger.ModuleDatabase)

	if connString == "" {
		return nil, ErrDatabaseURLMissing
	}

	cfg, err := pgxpool.ParseConfig(connString)
	if err != nil {
		return nil, err
	}
	cfg.MaxConns = 10
	cfg.MinConns = 1
	cfg.MaxConnIdleTime = 5 * time.Minute
	cfg.MaxConnLifetime = 30 * time.Minute
	cfg.ConnConfig.ConnectTimeout = 3 * time.Second
	if _, ok := cfg.ConnConfig.RuntimeParams["application_name"]; !ok {
		cfg.ConnConfig.RuntimeParams["application_name"] = "se7en"
	}
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		log.ErrorContext(ctx, "Connect failed", logger.Error(err))
		return nil, err
	}
	if err := pool.Ping(ctx); err != nil {
		log.ErrorContext(ctx, "Ping failed", logger.Error(err))
		pool.Close()
		return nil, err
	}

	var currentUser, statementTimeout, lockTimeout string
	if err := pool.QueryRow(ctx, "select current_user, current_setting('statement_timeout'), current_setting('lock_timeout')").Scan(&currentUser, &statementTimeout, &lockTimeout); err != nil {
		pool.Close()
		return nil, err
	}
	log.InfoContext(ctx, "database connection ready", "db_user", currentUser,
		"statement_timeout", statementTimeout, "lock_timeout", lockTimeout, "pool_max_conns", cfg.MaxConns)
	return &DB{
		log:  logger.Scope(baseLog, logger.LayerStorage, logger.ModuleDatabase),
		pool: pool}, nil
}

func Close(db *DB) {
	if db != nil && db.pool != nil {
		db.pool.Close()
		db.log.Info("database pool closed")
	}
}
