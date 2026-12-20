package chat

import (
	"context"

	"github.com/go-park-mail-ru/2026_2_se7en/internal/apperrors"
	"github.com/go-park-mail-ru/2026_2_se7en/internal/messenger/models"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

func (r *ChatRepositoryImpl) RecordMessageViews(ctx context.Context, userID, chatID uuid.UUID, messageIDs []uuid.UUID) ([]models.MessageViewsCount, error) {
	const record = `
		with eligible as materialized (
			select m.id, m.user_id
			from message m join chat c on c.id = m.chat_id
			where c.id = $1 and c.type = 'channel' and c.deleted_at is null
			  and (c.is_public or exists (
				select 1 from user_in_chat member
				where member.chat_id = c.id and member.user_id = $2 and member.deleted_at is null
			  ))
			  and m.id = any($3::uuid[]) and m.deleted_at is null and m.reply_to_message_id is null
			order by m.id for no key update of m
		), inserted as (
			insert into message_view (message_id, user_id)
			select id, $2 from eligible where user_id <> $2
			on conflict (message_id, user_id) do nothing
			returning message_id
		)
		select e.id, (i.message_id is not null)
		from eligible e left join inserted i on i.message_id = e.id
	`
	const countViews = `
		select id, (select count(*)::int from message_view where message_id = post.id)
		from unnest($1::uuid[]) as post(id)
	`
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return nil, apperrors.WrapDatabase(err)
	}
	defer tx.Rollback(ctx)

	rows, err := tx.Query(ctx, record, chatID, userID, messageIDs)
	if err != nil {
		return nil, apperrors.WrapDatabase(err)
	}
	ids := make([]uuid.UUID, 0, len(messageIDs))
	changed := make(map[uuid.UUID]bool, len(messageIDs))
	for rows.Next() {
		var id uuid.UUID
		var inserted bool
		if err := rows.Scan(&id, &inserted); err != nil {
			rows.Close()
			return nil, apperrors.WrapDatabase(err)
		}
		ids = append(ids, id)
		changed[id] = inserted
	}
	if err := rows.Err(); err != nil {
		return nil, apperrors.WrapDatabase(err)
	}

	rows, err = tx.Query(ctx, countViews, ids)
	if err != nil {
		return nil, apperrors.WrapDatabase(err)
	}
	counts, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (models.MessageViewsCount, error) {
		var item models.MessageViewsCount
		err := row.Scan(&item.MessageID, &item.ViewsCount)
		item.Changed = changed[item.MessageID]
		return item, err
	})
	if err != nil {
		return nil, apperrors.WrapDatabase(err)
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, apperrors.WrapDatabase(err)
	}
	return counts, nil
}
