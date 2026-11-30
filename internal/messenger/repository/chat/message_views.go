package chat

import (
	"context"

	"github.com/go-park-mail-ru/2026_2_se7en/internal/apperrors"
	"github.com/go-park-mail-ru/2026_2_se7en/internal/infrastructure/http/observability/logger"
	"github.com/go-park-mail-ru/2026_2_se7en/internal/messenger/models"
	"github.com/google/uuid"
)

func (r *ChatRepositoryImpl) RecordMessageViews(ctx context.Context, userID, chatID uuid.UUID, messageIDs []uuid.UUID) ([]models.MessageViewsCount, error) {
	const query = `
		with access as materialized (
			select c.id
			from chat c
			where c.id = $1 and c.type = 'channel' and c.deleted_at is null
			  and (c.is_public or exists (
				select 1 from user_in_chat member
				where member.chat_id = c.id and member.user_id = $2 and member.deleted_at is null
			  ))
		), eligible as materialized (
			select m.id, m.user_id
			from message m join access c on c.id = m.chat_id
			where m.id = any($3::uuid[]) and m.deleted_at is null
		), inserted as (
			insert into message_view (message_id, user_id)
			select e.id, $2 from eligible e where e.user_id <> $2
			on conflict (message_id, user_id) do nothing
			returning message_id
		)
		select e.id, count(v.user_id)::int, (inserted.message_id is not null)
		from eligible e
		left join message_view v on v.message_id = e.id
		left join inserted on inserted.message_id = e.id
		group by e.id, inserted.message_id
	`
	rows, err := r.pool.Query(ctx, query, chatID, userID, messageIDs)
	if err != nil {
		r.log.ErrorContext(ctx, "RecordMessageViews failed", logger.Error(err))
		return nil, apperrors.WrapDatabase(err)
	}
	defer rows.Close()

	counts := make([]models.MessageViewsCount, 0, len(messageIDs))
	for rows.Next() {
		var item models.MessageViewsCount
		if err := rows.Scan(&item.MessageID, &item.ViewsCount, &item.Changed); err != nil {
			return nil, apperrors.WrapDatabase(err)
		}
		counts = append(counts, item)
	}
	if err := rows.Err(); err != nil {
		return nil, apperrors.WrapDatabase(err)
	}
	return counts, nil
}
