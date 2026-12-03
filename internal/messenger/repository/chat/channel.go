package chat

import (
	"context"
	"errors"

	"github.com/go-park-mail-ru/2026_2_se7en/internal/apperrors"
	"github.com/go-park-mail-ru/2026_2_se7en/internal/messenger/models"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

func (r *ChatRepositoryImpl) CreateChannel(ctx context.Context, userID uuid.UUID, name string, description *string, public, commentsEnabled bool) (*models.ChatDetail, error) {
	return r.createCommunity(ctx, userID, name, description, nil, models.ChatTypeChannel, public, commentsEnabled)
}

func (r *ChatRepositoryImpl) AdvanceChannelRead(ctx context.Context, userID, chatID, messageID uuid.UUID) (bool, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return false, apperrors.WrapDatabase(err)
	}
	defer tx.Rollback(ctx)

	chatType, _, err := activeRole(ctx, tx, userID, chatID)
	if err != nil {
		return false, err
	}
	if chatType != models.ChatTypeChannel {
		return false, models.ErrInvalidChatOperation
	}

	const advance = `
		with post as (
			select id, created_at from message
			where id = $3 and chat_id = $2 and reply_to_message_id is null and deleted_at is null
		), advanced as (
			update user_in_chat member
			set channel_read_at = post.created_at, channel_read_id = post.id
			from post
			where member.user_id = $1 and member.chat_id = $2 and member.deleted_at is null
			  and (member.channel_read_at is null or
			       (member.channel_read_at, member.channel_read_id) < (post.created_at, post.id))
			returning member.id
		)
		select exists (select 1 from post), exists (select 1 from advanced)
	`
	var exists, changed bool
	if err := tx.QueryRow(ctx, advance, userID, chatID, messageID).Scan(&exists, &changed); err != nil {
		return false, apperrors.WrapDatabase(err)
	}
	if !exists {
		return false, models.ErrMessageNotFound
	}
	if err := tx.Commit(ctx); err != nil {
		return false, apperrors.WrapDatabase(err)
	}
	return changed, nil
}

const sqlPublicChannel = sqlChatDetail + ` and c.type = 'channel' and c.is_public`

func (r *ChatRepositoryImpl) PreviewChannel(ctx context.Context, userID, chatID uuid.UUID) (*models.ChatDetail, error) {
	return scanDetail(r.pool.QueryRow(ctx, sqlPublicChannel, userID, chatID))
}

func (r *ChatRepositoryImpl) SubscribeChannel(ctx context.Context, userID, chatID uuid.UUID) (*models.ChatDetail, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return nil, apperrors.WrapDatabase(err)
	}
	defer tx.Rollback(ctx)
	var id uuid.UUID
	err = tx.QueryRow(ctx, `select id from chat where id=$1 and type='channel' and is_public and deleted_at is null for update`, chatID).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, models.ErrChatNotFound
	}
	if err != nil {
		return nil, apperrors.WrapDatabase(err)
	}
	err = insertCommunityMember(ctx, tx, chatID, userID, models.ChatTypeChannel)
	if err != nil && !errors.Is(err, models.ErrChatMemberExists) {
		return nil, err
	}
	detail, err := scanDetail(tx.QueryRow(ctx, sqlFindForUser, userID, chatID))
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, apperrors.WrapDatabase(err)
	}
	return detail, nil
}
