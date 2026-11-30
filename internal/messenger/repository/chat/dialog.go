package chat

import (
	"context"
	"errors"
	"sort"

	"github.com/go-park-mail-ru/2026_2_se7en/internal/apperrors"
	"github.com/go-park-mail-ru/2026_2_se7en/internal/infrastructure/http/observability/logger"
	"github.com/go-park-mail-ru/2026_2_se7en/internal/messenger/models"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

func (r *ChatRepositoryImpl) CreateChat(ctx context.Context, userID, peerID uuid.UUID) (uuid.UUID, models.DialogStatus, error) {
	if userID == peerID {
		return uuid.Nil,
			models.DialogExisting,
			models.ErrInvalidChatOperation
	}

	tx, err := r.pool.Begin(ctx)
	if err != nil {
		r.log.ErrorContext(ctx, "CreateChat failed", logger.Error(err))
		return uuid.Nil,
			models.DialogExisting,
			apperrors.WrapDatabase(err)
	}
	defer tx.Rollback(ctx)

	ids := []string{
		userID.String(),
		peerID.String(),
	}
	sort.Strings(ids)

	const lockDialog = `
		select pg_advisory_xact_lock(
			hashtextextended($1, 0)
		)
	`
	if _, err := tx.Exec(ctx, lockDialog, ids[0]+ids[1]); err != nil {
		r.log.ErrorContext(ctx, "CreateChat failed", logger.Error(err))
		return uuid.Nil,
			models.DialogExisting,
			apperrors.WrapDatabase(err)
	}

	const findDialog = `
		select c.id
		from chat c
		join user_in_chat actor
			on actor.chat_id = c.id
			and actor.user_id = $1
		join user_in_chat peer
			on peer.chat_id = c.id
			and peer.user_id = $2
		where c.type = 'dialog'
			and c.deleted_at is null
		order by c.created_at
		limit 1
	`

	var chatID uuid.UUID
	err = tx.QueryRow(ctx, findDialog, userID, peerID).Scan(&chatID)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		r.log.ErrorContext(ctx, "CreateChat failed", logger.Error(err))
		return uuid.Nil,
			models.DialogExisting,
			apperrors.WrapDatabase(err)
	}

	dialogStatus := models.DialogExisting

	if errors.Is(err, pgx.ErrNoRows) {
		const insertDialog = `
			insert into chat (
				name,
				type,
				members_count
			)
			values (
				null,
				'dialog',
				2
			)
			returning id
		`
		if err := tx.QueryRow(ctx, insertDialog).Scan(&chatID); err != nil {
			return uuid.Nil,
				models.DialogExisting,
				apperrors.WrapDatabase(err)
		}

		memberRole, err := role(ctx, tx, "member")
		if err != nil {
			return uuid.Nil,
				models.DialogExisting,
				err
		}

		const insertMembers = `
			insert into user_in_chat (
				user_id,
				chat_id,
				role_id
			)
			values
				($1, $3, $4),
				($2, $3, $4)
		`
		if _, err := tx.Exec(ctx, insertMembers, userID, peerID, chatID, memberRole); err != nil {
			return uuid.Nil,
				models.DialogExisting,
				apperrors.WrapDatabase(err)
		}

		dialogStatus = models.DialogCreated
	} else {
		memberRole, err := role(ctx, tx, "member")
		if err != nil {
			return uuid.Nil,
				models.DialogExisting,
				err
		}

		const restoreMember = `
			insert into user_in_chat (
				user_id,
				chat_id,
				role_id
			)
			select $1, $2, $3
			where not exists (
				select 1
				from user_in_chat
				where user_id = $1
					and chat_id = $2
					and deleted_at is null
			)
		`
		tag, err := tx.Exec(ctx, restoreMember, userID, chatID, memberRole)
		if err != nil {
			return uuid.Nil,
				models.DialogExisting,
				apperrors.WrapDatabase(err)
		}

		if tag.RowsAffected() > 0 {
			dialogStatus = models.DialogRestored
		}

		const updateCount = `
			update chat
			set members_count = (
				select count(*)
				from user_in_chat
				where chat_id = $1
					and deleted_at is null
			),
			updated_at = now()
			where id = $1
		`
		if _, err := tx.Exec(ctx, updateCount, chatID); err != nil {
			return uuid.Nil,
				models.DialogExisting,
				apperrors.WrapDatabase(err)
		}
	}

	if err := tx.Commit(ctx); err != nil {
		r.log.ErrorContext(ctx, "CreateChat failed", logger.Error(err))
		return uuid.Nil,
			models.DialogExisting,
			apperrors.WrapDatabase(err)
	}

	return chatID, dialogStatus, nil
}

func (r *ChatRepositoryImpl) HideDialog(ctx context.Context, userID, chatID uuid.UUID) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		r.log.ErrorContext(ctx, "HideDialog failed", logger.Error(err))
		return apperrors.WrapDatabase(err)
	}
	defer tx.Rollback(ctx)

	chatType, _, err := activeRole(ctx, tx, userID, chatID)
	if err != nil {
		return err
	}
	if chatType != "dialog" {
		return models.ErrInvalidChatOperation
	}

	const hideMember = `
		update user_in_chat
		set deleted_at = now(),
			updated_at = now()
		where user_id = $1
			and chat_id = $2
			and deleted_at is null
	`
	tag, err := tx.Exec(ctx, hideMember, userID, chatID)
	if err != nil {
		r.log.ErrorContext(ctx, "HideDialog failed", logger.Error(err))
		return apperrors.WrapDatabase(err)
	}
	if tag.RowsAffected() == 0 {
		return models.ErrChatMemberNotFound
	}

	const updateCount = `
		update chat
		set members_count = (
			select count(*)
			from user_in_chat
			where chat_id = $1
				and deleted_at is null
		),
		updated_at = now()
		where id = $1
	`
	if _, err := tx.Exec(ctx, updateCount, chatID); err != nil {
		r.log.ErrorContext(ctx, "HideDialog failed", logger.Error(err))
		return apperrors.WrapDatabase(err)
	}

	if err := tx.Commit(ctx); err != nil {
		r.log.ErrorContext(ctx, "HideDialog failed", logger.Error(err))
		return apperrors.WrapDatabase(err)
	}

	return nil
}
