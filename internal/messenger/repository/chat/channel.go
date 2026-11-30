package chat

import (
	"context"

	"github.com/go-park-mail-ru/2026_2_se7en/internal/apperrors"
	"github.com/go-park-mail-ru/2026_2_se7en/internal/messenger/models"
	"github.com/google/uuid"
)

func (r *ChatRepositoryImpl) CreateChannel(ctx context.Context, userID uuid.UUID, name string, description *string) (*models.ChatDetail, error) {
	return r.createCommunity(ctx, userID, name, description, nil, models.ChatTypeChannel)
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
			where id = $3 and chat_id = $2 and deleted_at is null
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
