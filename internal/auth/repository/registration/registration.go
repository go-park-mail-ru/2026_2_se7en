package registration

import (
	"context"
	"errors"
	"github.com/mailru/easyjson"

	"github.com/go-park-mail-ru/2026_2_se7en/internal/auth/models"
	"github.com/go-park-mail-ru/2026_2_se7en/internal/infrastructure/postgres"
	transaction "github.com/go-park-mail-ru/2026_2_se7en/internal/infrastructure/tx"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

type Repository struct{ pool postgres.DBPool }

func New(pool postgres.DBPool) *Repository { return &Repository{pool: pool} }
func (r *Repository) Mutate(ctx context.Context, email string, id uuid.UUID, fn func(context.Context, *models.PendingRegistration) (*models.PendingRegistration, error)) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	ctx = transaction.WithTx(ctx, tx)

	var row pgx.Row
	if email != "" {
		if _, err = tx.Exec(ctx, `select pg_advisory_xact_lock(hashtextextended($1, 146))`, email); err != nil {
			return err
		}
		row = tx.QueryRow(ctx, `select id, user_data, password_hash, code_hash, expires_at, resend_at, attempts, send_id, send_until from pending_registration where email=$1 for update`, email)
	} else {
		row = tx.QueryRow(ctx, `select id, user_data, password_hash, code_hash, expires_at, resend_at, attempts, send_id, send_until from pending_registration where id=$1 for update`, id)
	}
	p := &models.PendingRegistration{}
	var data []byte
	err = row.Scan(&p.ID, &data, &p.PasswordHash, &p.CodeHash, &p.ExpiresAt, &p.ResendAt, &p.Attempts, &p.SendID, &p.SendUntil)
	if errors.Is(err, pgx.ErrNoRows) {
		p = nil
	} else if err != nil {
		return err
	} else {
		p.User = new(models.User)
		if err = easyjson.Unmarshal(data, p.User); err != nil {
			return err
		}
	}
	next, err := fn(ctx, p)
	if err != nil {
		return err
	}
	if next == nil {
		if p != nil {
			_, err = tx.Exec(ctx, `delete from pending_registration where id=$1`, p.ID)
		}
	} else {
		data, err = easyjson.Marshal(next.User)
		if err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `insert into pending_registration (id,email,user_data,password_hash,code_hash,expires_at,resend_at,attempts,send_id,send_until) values ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10) on conflict (email) do update set id=excluded.id,user_data=excluded.user_data,password_hash=excluded.password_hash,code_hash=excluded.code_hash,expires_at=excluded.expires_at,resend_at=excluded.resend_at,attempts=excluded.attempts,send_id=excluded.send_id,send_until=excluded.send_until`, next.ID, next.User.Email, data, next.PasswordHash, next.CodeHash, next.ExpiresAt, next.ResendAt, next.Attempts, next.SendID, next.SendUntil)
	}
	if err != nil {
		return err
	}

	return tx.Commit(ctx)
}
