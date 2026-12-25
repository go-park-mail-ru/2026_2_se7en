package chat

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/go-park-mail-ru/2026_2_se7en/internal/apperrors"
	"github.com/go-park-mail-ru/2026_2_se7en/internal/infrastructure/http/observability/logger"
	"github.com/go-park-mail-ru/2026_2_se7en/internal/infrastructure/postgres"
	"github.com/go-park-mail-ru/2026_2_se7en/internal/messenger/models"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

type ChatRepositoryImpl struct {
	log  *slog.Logger
	pool postgres.DBPool
}

func NewChatRepository(pool postgres.DBPool, baseLog *slog.Logger) *ChatRepositoryImpl {
	return &ChatRepositoryImpl{
		log:  logger.Scope(baseLog, logger.LayerRepository, logger.ModuleChat),
		pool: pool,
	}
}

func (r *ChatRepositoryImpl) IsMember(ctx context.Context, userID, chatID uuid.UUID) (*models.ChatMembership, error) {
	const query = `
		select exists (
			select 1
			from user_in_chat member
			join chat c
				on c.id = member.chat_id
				and c.deleted_at is null
			where member.user_id = $1
				and member.chat_id = $2
				and member.deleted_at is null
		)
	`

	var isMember bool
	err := r.pool.QueryRow(ctx, query, userID, chatID).Scan(&isMember)
	if err != nil {
		r.log.ErrorContext(ctx, "IsMember failed", logger.Error(err))
		return nil, apperrors.WrapDatabase(err)
	}

	return &models.ChatMembership{
		IsMember: isMember,
	}, nil
}

const sqlActiveChatMembers = `
	from user_in_chat member
	join chat c
		on c.id = member.chat_id
		and c.deleted_at is null
	where member.chat_id = $1
		and member.deleted_at is null
`

func (r *ChatRepositoryImpl) GetActiveMemberIDs(ctx context.Context, chatID uuid.UUID) ([]uuid.UUID, error) {
	rows, err := r.pool.Query(ctx, `select member.user_id`+sqlActiveChatMembers, chatID)
	if err != nil {
		r.log.ErrorContext(ctx, "GetActiveMemberIDs failed", logger.Error(err))
		return nil, apperrors.WrapDatabase(err)
	}
	defer rows.Close()

	ids := make([]uuid.UUID, 0)
	for rows.Next() {
		var id uuid.UUID
		if err := rows.Scan(&id); err != nil {
			return nil, apperrors.WrapDatabase(err)
		}
		ids = append(ids, id)
	}

	if err := rows.Err(); err != nil {
		return nil, apperrors.WrapDatabase(err)
	}
	return ids, nil
}

func (r *ChatRepositoryImpl) GetChatNotificationRecipients(ctx context.Context, chatID uuid.UUID) ([]models.ChatNotificationRecipient, error) {
	rows, err := r.pool.Query(ctx, `select member.user_id, member.is_muted`+sqlActiveChatMembers, chatID)
	if err != nil {
		return nil, apperrors.WrapDatabase(err)
	}
	recipients, err := pgx.CollectRows(rows, pgx.RowToStructByPos[models.ChatNotificationRecipient])
	return recipients, apperrors.WrapDatabase(err)
}

func (r *ChatRepositoryImpl) SetChatMuted(ctx context.Context, userID, chatID uuid.UUID, muted bool) error {
	const query = `
		update user_in_chat member
		set is_muted = $3
		from chat c
		where member.chat_id = c.id
			and c.id = $2 and c.deleted_at is null
			and member.user_id = $1 and member.deleted_at is null
	`
	result, err := r.pool.Exec(ctx, query, userID, chatID, muted)
	if err != nil {
		return apperrors.WrapDatabase(err)
	}
	if result.RowsAffected() == 0 {
		return models.ErrChatNotFound
	}
	return nil
}

const sqlPeerIDSubquery = `
	left join lateral (
		select peer_member.user_id
		from user_in_chat peer_member
		where c.type = 'dialog'
			and peer_member.chat_id = c.id
			and peer_member.user_id <> $1
		order by
			(peer_member.deleted_at is null) desc,
			peer_member.created_at desc
		limit 1
	) peer
`

const sqlPeerIDJoin = sqlPeerIDSubquery + ` on true
`

func (r *ChatRepositoryImpl) GetDialogPeerIDs(ctx context.Context, userID uuid.UUID) ([]uuid.UUID, error) {
	const query = `
		select distinct peer.user_id
		from chat c
		join user_in_chat member on member.chat_id = c.id
			and member.user_id = $1 and member.deleted_at is null
		` + sqlPeerIDJoin + `
		where c.type = 'dialog' and c.deleted_at is null and peer.user_id is not null
	`
	rows, err := r.pool.Query(ctx, query, userID)
	if err != nil {
		r.log.ErrorContext(ctx, "GetDialogPeerIDs failed", logger.Error(err))
		return nil, apperrors.WrapDatabase(err)
	}
	return pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
}

var sqlListUserChats = `
	with visible_chats as (
		select
			c.id,
			c.icon_id,
			peer.user_id as peer_id,
			coalesce(c.name, '') as name,
			c.description,
			c.type,
			c.members_count,
			c.created_at,
			c.updated_at,
			c.deleted_at,
			last_message.id as message_id,
 last_message.user_id as message_user_id,
 last_message.is_read as message_is_read,
			last_message.sticker_id as message_sticker_id,
			last_message.content as message_content,
			last_message.type as message_type,
			last_message.created_at as message_created_at,
			(
				select count(*)
				from message unread
				where member.id is not null
					and unread.chat_id = c.id
					and unread.deleted_at is null
					and not exists (
						select 1 from message_hidden_for_user hidden
						where hidden.user_id = $1 and hidden.message_id = unread.id
					)
					and case when c.type = 'channel' then
						(member.channel_read_at is null or
							(unread.created_at, unread.id) > (member.channel_read_at, member.channel_read_id))
						and unread.reply_to_message_id is null
					else not unread.is_read end
					and unread.user_id <> $1
			) as unread_count,
			coalesce(member.is_muted, false) as is_muted,
			greatest(
				c.updated_at,
				coalesce(
					last_message.created_at,
					c.updated_at
				)
			) as activity_at
		from chat c
		left join user_in_chat member
			on member.chat_id = c.id
			and member.user_id = $1
			and member.deleted_at is null
		` + sqlPeerIDJoin + `
		left join lateral (
			select
				m.id,
 m.user_id,
 case when c.type = 'channel' then coalesce((m.created_at, m.id) <= (member.channel_read_at, member.channel_read_id), false) else m.is_read end as is_read,
				m.sticker_id,
				` + voiceSummary("m") + ` as content,
				m.type,
				m.created_at
			from message m
			where member.id is not null
				and m.chat_id = c.id
				and m.deleted_at is null
				and (c.type <> 'channel' or m.reply_to_message_id is null)
				and not exists (
					select 1 from message_hidden_for_user hidden
					where hidden.user_id = $1 and hidden.message_id = m.id
				)
			order by m.created_at desc, m.id desc
			limit 1
		) last_message on true
		where c.deleted_at is null
			and (member.id is not null or ($6 <> '' and c.type = 'channel' and c.is_public))
			and (
				$3::text = ''
				or c.type::text = $3::text
			)
			and ($6 = '' or strpos(lower(coalesce(c.name, '')), lower($6)) > 0
				or peer.user_id = any($7::uuid[]))
	)
	select
		id,
		icon_id,
		peer_id,
		name,
		description,
		type,
		members_count,
		created_at,
		updated_at,
		deleted_at,
		message_id,
 message_user_id,
 message_is_read,
		message_sticker_id,
		message_content,
		message_type,
		message_created_at,
		unread_count,
		is_muted,
		activity_at
	from visible_chats
	where (
		$4::timestamptz is null
		or (activity_at, id) <
			($4::timestamptz, $5::uuid)
	)
	order by activity_at desc, id desc
	limit $2
`

const sqlChatDetail = `
	select
		c.id,
		c.icon_id,
		peer.user_id as peer_id,
		coalesce(c.name, '') as name,
		c.description,
		c.type,
		c.members_count,
		c.created_at,
		c.updated_at,
		c.deleted_at,
		coalesce(role.type, 'guest'), c.is_public, c.comments_enabled, coalesce(member.is_muted, false)
	from chat c
	left join user_in_chat member
		on member.chat_id = c.id
		and member.user_id = $1
		and member.deleted_at is null
	left join chat_role role
		on role.id = member.role_id
	` + sqlPeerIDJoin + `
	where c.id = $2
		and c.deleted_at is null
`

const sqlFindForUser = sqlChatDetail + ` and member.id is not null`

func (r *ChatRepositoryImpl) GetListUserChats(
	ctx context.Context,
	userID uuid.UUID,
	limit int,
	chatType string,
	cursorTime *time.Time,
	cursorID uuid.UUID,
	search string,
	peerMatches []uuid.UUID,
) ([]*models.ChatListItem, error) {
	rows, err := r.pool.Query(ctx, sqlListUserChats, userID, limit, chatType, cursorTime, cursorID, search, peerMatches)
	if err != nil {
		r.log.ErrorContext(ctx, "GetListUserChats failed", logger.Error(err))
		return nil, apperrors.WrapDatabase(err)
	}
	defer rows.Close()

	items := make([]*models.ChatListItem, 0)
	for rows.Next() {
		var dbItem ChatListItemDB
		var messageID, messageUserID *uuid.UUID
		var messageIsRead *bool
		var messageStickerID *uuid.UUID
		var messageContent *string
		var messageType *string
		var messageCreatedAt *time.Time

		err := rows.Scan(
			&dbItem.Chat.ID,
			&dbItem.Chat.IconID,
			&dbItem.Chat.PeerID,
			&dbItem.Chat.Name,
			&dbItem.Chat.Description,
			&dbItem.Chat.Type,
			&dbItem.Chat.MembersCount,
			&dbItem.Chat.CreatedAt,
			&dbItem.Chat.UpdatedAt,
			&dbItem.Chat.DeletedAt,
			&messageID,
			&messageUserID,
			&messageIsRead,
			&messageStickerID,
			&messageContent,
			&messageType,
			&messageCreatedAt,
			&dbItem.UnreadCount,
			&dbItem.IsMuted,
			&dbItem.ActivityAt,
		)
		if err != nil {
			r.log.ErrorContext(ctx, "GetListUserChats failed", logger.Error(err))
			return nil, apperrors.WrapDatabase(err)
		}

		if messageID != nil && messageUserID != nil && messageIsRead != nil && messageType != nil && messageCreatedAt != nil {
			dbItem.LastMessage = &MessagePreviewDB{
				ID:        *messageID,
				UserID:    *messageUserID,
				IsRead:    *messageIsRead,
				StickerID: messageStickerID,
				Content:   messageContent,
				Type:      *messageType,
				CreatedAt: *messageCreatedAt,
			}
		}

		items = append(items, ChatListItemDBToModel(&dbItem))
	}

	if err := rows.Err(); err != nil {
		r.log.ErrorContext(ctx, "GetListUserChats failed", logger.Error(err))
		return nil, apperrors.WrapDatabase(err)
	}

	return items, nil
}

func scanDetail(row pgx.Row) (*models.ChatDetail, error) {
	var public, muted bool
	var db ChatDetailDB
	chat := &db.Chat

	err := row.Scan(
		&chat.ID,
		&chat.IconID,
		&chat.PeerID,
		&chat.Name,
		&chat.Description,
		&chat.Type,
		&chat.MembersCount,
		&chat.CreatedAt,
		&chat.UpdatedAt,
		&chat.DeletedAt,
		&db.Role, &public, &db.CommentsEnabled, &muted,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, models.ErrChatNotFound
	}
	if err != nil {
		return nil, apperrors.WrapDatabase(err)
	}

	detail := ChatDetailDBToModel(&db)
	detail.IsPublic = public
	detail.IsMuted = muted
	return detail, nil
}

func (r *ChatRepositoryImpl) GetChat(ctx context.Context, userID, chatID uuid.UUID) (*models.ChatDetail, error) {
	detail, err := scanDetail(r.pool.QueryRow(ctx, sqlFindForUser, userID, chatID))
	if err != nil {
		r.log.ErrorContext(ctx, "GetChat failed", logger.Error(err))
		return nil, err
	}

	return detail, nil
}

func role(ctx context.Context, tx pgx.Tx, kind string) (uuid.UUID, error) {
	const query = `
		select id
		from chat_role
		where type = $1
	`

	var id uuid.UUID
	err := tx.QueryRow(ctx, query, kind).Scan(&id)
	return id, apperrors.WrapDatabase(err)
}

func activeRole(ctx context.Context, tx pgx.Tx, userID, chatID uuid.UUID) (models.ChatType, models.ChatRole, error) {
	const query = `
		select c.type, role.type
		from chat c
		join user_in_chat member
			on member.chat_id = c.id
		join chat_role role
			on role.id = member.role_id
		where c.id = $2
			and member.user_id = $1
			and c.deleted_at is null
			and member.deleted_at is null
		for update of c, member
	`

	var chatType models.ChatType
	var roleType models.ChatRole
	err := tx.QueryRow(ctx, query, userID, chatID).Scan(&chatType, &roleType)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", "", models.ErrChatNotFound
	}
	if err != nil {
		return "", "", apperrors.WrapDatabase(err)
	}

	return chatType, roleType, nil
}

func (r *ChatRepositoryImpl) DeleteChat(ctx context.Context, userID, chatID uuid.UUID) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		r.log.ErrorContext(ctx, "DeleteChat failed", logger.Error(err))
		return apperrors.WrapDatabase(err)
	}
	defer tx.Rollback(ctx)

	chatType, roleType, err := activeRole(ctx, tx, userID, chatID)
	if err != nil {
		return err
	}

	switch chatType {
	case models.ChatTypeDialog:
	case models.ChatTypeGroup, models.ChatTypeChannel:
		if roleType != models.ChatRoleCreator {
			return models.ErrChatPermissionDenied
		}
	default:
		return models.ErrInvalidChatOperation
	}

	const deleteChat = `
		update chat
		set deleted_at = now(),
			updated_at = now()
		where id = $1
			and deleted_at is null
	`
	if _, err := tx.Exec(ctx, deleteChat, chatID); err != nil {
		r.log.ErrorContext(ctx, "DeleteChat failed", logger.Error(err))
		return apperrors.WrapDatabase(err)
	}

	if err := tx.Commit(ctx); err != nil {
		r.log.ErrorContext(ctx, "DeleteChat failed", logger.Error(err))
		return apperrors.WrapDatabase(err)
	}

	return nil
}
