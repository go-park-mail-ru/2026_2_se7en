package chat

import (
	"context"
	"errors"
	"log/slog"
	"strings"

	"github.com/go-park-mail-ru/2026_2_se7en/internal/apperrors"
	"github.com/go-park-mail-ru/2026_2_se7en/internal/infrastructure/http/observability/logger"
	"github.com/go-park-mail-ru/2026_2_se7en/internal/messenger/models"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

func (r *ChatRepositoryImpl) GetNotificationMessage(ctx context.Context, userID, chatID, messageID uuid.UUID) (*models.NotificationMessage, error) {
	query := `
		select m.user_id, case when c.type = 'channel' then c.name end, c.icon_id, m.type, ` + voiceSummary("m") + `
		from message m
		join chat c on c.id = m.chat_id and c.deleted_at is null
		join user_in_chat member on member.chat_id = c.id and member.user_id = $1
		where c.id = $2 and m.id = $3 and m.deleted_at is null
			and m.user_id <> $1 and member.deleted_at is null and not member.is_muted
			and (c.type <> 'channel' or m.reply_to_message_id is null)
			and not exists (select 1 from message_hidden_for_user h where h.message_id = m.id and h.user_id = $1)
	`
	var m models.NotificationMessage
	err := r.pool.QueryRow(ctx, query, userID, chatID, messageID).Scan(&m.AuthorID, &m.ChannelName, &m.ChannelIconID, &m.Type, &m.Content)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, models.ErrMessageNotFound
	}
	if err != nil {
		return nil, apperrors.WrapDatabase(err)
	}
	return &m, nil
}

func (r *ChatRepositoryImpl) MessageExists(ctx context.Context, chatID, messageID uuid.UUID) (bool, error) {
	r.log.DebugContext(ctx, "database operation", logger.KeyOperation, "MessageExists", slog.Any(logger.KeyChatID, chatID), slog.Any(logger.KeyMessageID, messageID))

	const query = `
		select exists (
			select 1 from message
			where id = $1 and chat_id = $2
		)
	`
	var exists bool
	err := r.pool.QueryRow(ctx, query, messageID, chatID).Scan(&exists)
	return exists, apperrors.WrapDatabase(err)
}

func (r *ChatRepositoryImpl) GetListMessages(ctx context.Context, userID, chatID uuid.UUID, limit int, before *uuid.UUID) ([]models.Message, error) {
	return r.listMessages(ctx, userID, &chatID, limit, before, nil, "", false, nil)
}

func (r *ChatRepositoryImpl) SearchMessages(ctx context.Context, userID uuid.UUID, chatID, before *uuid.UUID, limit int, query string) ([]models.Message, error) {
	return r.listMessages(ctx, userID, chatID, limit, before, nil, query, false, nil)
}

func (r *ChatRepositoryImpl) GetForwardMessages(ctx context.Context, userID, chatID uuid.UUID, limit int, after *uuid.UUID) ([]models.Message, error) {
	if after != nil {
		return r.listMessages(ctx, userID, &chatID, limit, nil, after, "", false, nil)
	}
	return r.listMessages(ctx, userID, &chatID, limit, nil, nil, "", true, nil)
}

func (r *ChatRepositoryImpl) GetMessageComments(ctx context.Context, userID, chatID, postID uuid.UUID, limit int, before *uuid.UUID) ([]models.Message, error) {
	var postExists bool
	const checkPost = `
		select exists (
			select 1
			from chat c
			join user_in_chat member on member.chat_id = c.id and member.user_id = $1 and member.deleted_at is null
			join message post on post.chat_id = c.id and post.id = $3 and post.reply_to_message_id is null and post.deleted_at is null
			where c.id = $2 and c.type = 'channel' and c.deleted_at is null
		)
	`
	if err := r.pool.QueryRow(ctx, checkPost, userID, chatID, postID).Scan(&postExists); err != nil {
		return nil, apperrors.WrapDatabase(err)
	}
	if !postExists {
		return nil, models.ErrMessageNotFound
	}
	return r.listMessages(ctx, userID, &chatID, limit, before, nil, "", false, &postID)
}

func (r *ChatRepositoryImpl) listMessages(ctx context.Context, userID uuid.UUID, chatID *uuid.UUID, limit int, before, after *uuid.UUID, search string, fromUnread bool, replyTo *uuid.UUID) ([]models.Message, error) {
	r.log.DebugContext(ctx, "database operation", logger.KeyOperation, "GetListMessages", slog.Any(logger.KeyTargetID, userID), slog.Any(logger.KeyChatID, chatID))

	query := `
		with visible_chats as (
			select c.id, c.type, c.name, member.channel_read_at, member.channel_read_id
			from chat c
			left join user_in_chat member on member.chat_id = c.id and member.user_id = $1 and member.deleted_at is null
			where c.deleted_at is null
				and ($2::uuid is null or c.id = $2)
				and (member.id is not null or ($2::uuid is not null and c.type = 'channel' and c.is_public))
		), boundary as (
			select m.created_at, m.id
			from message m
			join visible_chats c on c.id = m.chat_id
			where m.id = coalesce($4::uuid, $5::uuid)
		), first_unread as (
			select m.created_at, m.id
			from message m
			join visible_chats c on c.id = m.chat_id
			where $7 and m.user_id <> $1 and m.deleted_at is null
				and (c.type <> 'channel' or m.reply_to_message_id is null)
				and not exists (
					select 1 from message_hidden_for_user hidden
					where hidden.message_id = m.id and hidden.user_id = $1
				)
				and case when c.type = 'channel' then
					(c.channel_read_at is null or (m.created_at, m.id) > (c.channel_read_at, c.channel_read_id))
					else not m.is_read end
			order by m.created_at, m.id
			limit 1
		)
		select m.id, m.user_id, m.chat_id, m.sticker_id,
			case when m.deleted_at is null and hidden.message_id is null then m.content end,
			m.is_edited, case when c.type = 'channel' then
				coalesce((m.created_at, m.id) <= (c.channel_read_at, c.channel_read_id), false)
				else m.is_read end,
			m.type, m.created_at, m.updated_at, m.deleted_at,
			(m.deleted_at is not null or hidden.message_id is not null),
			(m.deleted_at is null and hidden.message_id is not null),
			coalesce(reply.id::text, ''), coalesce(reply.user_id::text, ''),
			reply.sticker_id,
			case when reply.deleted_at is null and hidden_reply.message_id is null then ` + voiceSummary("reply") + ` end,
			(reply.deleted_at is not null or hidden_reply.message_id is not null),
			case when $2::uuid is null then c.name else '' end,
			peer.user_id,
			(select count(*)::int from message_view v where v.message_id = m.id),
			case when c.type = 'channel' and m.reply_to_message_id is null then
				(select count(*)::int from message comment where comment.reply_to_message_id = m.id and comment.deleted_at is null)
				else 0 end
		from message m
		join visible_chats c on c.id = m.chat_id
		left join message_hidden_for_user hidden on hidden.message_id = m.id and hidden.user_id = $1
		left join message reply on reply.id = m.reply_to_message_id and reply.chat_id = m.chat_id
		left join message_hidden_for_user hidden_reply on hidden_reply.message_id = reply.id and hidden_reply.user_id = $1
		` + sqlPeerIDSubquery + ` on $2::uuid is null
		where ($3 = '' or (m.deleted_at is null and hidden.message_id is null
			and strpos(lower(m.content), lower($3)) > 0))
			and ($4::uuid is null or (m.created_at, m.id) < (select created_at, id from boundary))
			and ($5::uuid is null or (m.created_at, m.id) > (select created_at, id from boundary))
			and (not $7 or (m.created_at, m.id) >= (select created_at, id from first_unread))
			and (c.type <> 'channel' or $8::uuid is not null or m.reply_to_message_id is null)
			and ($8::uuid is null or m.reply_to_message_id = $8)
			and ($8::uuid is null or exists (
				select 1 from message post
				where post.id = $8 and post.chat_id = c.id and post.reply_to_message_id is null
			))
		order by case when $5::uuid is not null or $7 then m.created_at end,
			case when $5::uuid is not null or $7 then m.id end,
			m.created_at desc, m.id desc
		limit $6
	`
	rows, err := r.pool.Query(ctx, query, userID, chatID, search, before, after, limit, fromUnread, replyTo)

	if err != nil {
		r.log.ErrorContext(ctx, "GetListMessages failed", logger.Error(err))

		return nil, apperrors.WrapDatabase(err)
	}

	defer rows.Close()
	items := make([]models.Message, 0)
	for rows.Next() {
		var db MessageDB
		var replyID, replyUserID string
		var replyStickerID *uuid.UUID
		var replyContent *string
		var chatName string
		var peerID *uuid.UUID
		var replyIsDeleted bool
		err = rows.Scan(
			&db.ID, &db.UserID, &db.ChatID, &db.StickerID,
			&db.Content, &db.IsEdited, &db.IsRead, &db.Type, &db.CreatedAt, &db.UpdatedAt,
			&db.DeletedAt, &db.IsDeleted, &db.DeletedForMe,
			&replyID, &replyUserID, &replyStickerID, &replyContent, &replyIsDeleted, &chatName, &peerID, &db.ViewsCount, &db.CommentsCount,
		)
		if err != nil {
			r.log.ErrorContext(ctx, "GetListMessages failed", logger.Error(err))

			return nil, apperrors.WrapDatabase(err)
		}

		message := MessageDBToModel(&db)
		message.ChatName = chatName
		message.ChatPeerID = peerID
		if replyID != "" && replyUserID != "" {
			parsedReplyID, parseErr := uuid.Parse(replyID)
			if parseErr != nil {
				r.log.ErrorContext(ctx, "GetListMessages failed", logger.Error(parseErr))
				return nil, apperrors.WrapDatabase(parseErr)
			}
			parsedReplyUserID, parseErr := uuid.Parse(replyUserID)
			if parseErr != nil {
				r.log.ErrorContext(ctx, "GetListMessages failed", logger.Error(parseErr))
				return nil, apperrors.WrapDatabase(parseErr)
			}
			message.ReplyTo = &models.MessageReplyPreview{
				ID:        parsedReplyID,
				UserID:    parsedReplyUserID,
				StickerID: replyStickerID,
				Content:   replyContent,
				IsDeleted: replyIsDeleted,
			}
		}
		items = append(items, message)
	}

	err = rows.Err()
	if err != nil {
		r.log.ErrorContext(ctx, "ReadRows failed", logger.Error(err))
	}
	if err != nil {
		return nil, apperrors.WrapDatabase(err)
	}
	rows.Close()
	return items, r.loadAttachments(ctx, items)
}

func (r *ChatRepositoryImpl) CreateMessage(ctx context.Context, userID, chatID uuid.UUID, replyToMessageID, stickerID *uuid.UUID, content *string, messageType string) (*models.Message, error) {
	message, _, err := r.createMessage(ctx, userID, chatID, replyToMessageID, stickerID, content, messageType, nil)
	return message, err
}

func (r *ChatRepositoryImpl) createMessage(ctx context.Context, userID, chatID uuid.UUID, replyToMessageID, stickerID *uuid.UUID, content *string, messageType string, submission *models.AttachmentSubmission) (*models.Message, bool, error) {
	r.log.DebugContext(ctx, "database operation", logger.KeyOperation, "CreateMessage", slog.Any(logger.KeyTargetID, userID), slog.Any(logger.KeyChatID, chatID))

	tx, err := r.pool.Begin(ctx)
	if err != nil {
		r.log.ErrorContext(ctx, "CreateMessage failed", logger.Error(err))

		return nil, false, apperrors.WrapDatabase(err)
	}

	defer tx.Rollback(ctx)
	var chatType models.ChatType
	var actorRole models.ChatRole
	const findMemberChat = `
		select c.type, role.type
		from user_in_chat uc
		join chat c on uc.chat_id = c.id
		join chat_role role on role.id = uc.role_id
		where uc.user_id = $1
			and c.id = $2
			and c.deleted_at is null
			and uc.deleted_at is null
		for share of c, uc
	`
	err = tx.QueryRow(ctx, findMemberChat, userID, chatID).Scan(&chatType, &actorRole)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, false, models.ErrChatNotFound
	}

	if err != nil {
		r.log.ErrorContext(ctx, "CreateMessage failed", logger.Error(err))

		return nil, false, apperrors.WrapDatabase(err)
	}

	if submission != nil {
		if chatType == models.ChatTypeChannel && replyToMessageID != nil {
			return nil, false, models.ErrInvalidChatOperation
		}
		existing, err := r.findAttachmentRequest(ctx, tx, userID, chatID, submission)
		if err != nil {
			return nil, false, err
		}
		if existing != uuid.Nil {
			var message models.Message
			var deleted bool
			err = tx.QueryRow(ctx, `select id,user_id,chat_id,type,content,created_at,updated_at,deleted_at is not null or
     exists(select 1 from message_hidden_for_user where message_id=message.id and user_id=$2)
     from message where id=$1`, existing, userID).Scan(&message.ID, &message.UserID, &message.ChatID, &message.Type, &message.Content, &message.CreatedAt, &message.UpdatedAt, &deleted)
			if err != nil {
				return nil, false, apperrors.WrapDatabase(err)
			}
			if deleted {
				return nil, false, models.ErrMessageNotFound
			}
			if err = tx.Commit(ctx); err != nil {
				return nil, false, apperrors.WrapDatabase(err)
			}
			items := []models.Message{message}
			if err = r.loadAttachments(ctx, items); err != nil {
				return nil, false, err
			}
			return &items[0], false, nil
		}
	}
	if chatType == models.ChatTypeChannel {
		if replyToMessageID == nil {
			if actorRole != models.ChatRoleCreator && actorRole != models.ChatRoleAdmin {
				return nil, false, models.ErrChatPermissionDenied
			}
		} else {
			var commentsEnabled bool
			if err := tx.QueryRow(ctx, `select comments_enabled from chat where id = $1`, chatID).Scan(&commentsEnabled); err != nil {
				return nil, false, apperrors.WrapDatabase(err)
			}
			if !commentsEnabled {
				return nil, false, models.ErrChatPermissionDenied
			}
		}
	}

	var replyPreview *models.MessageReplyPreview
	if replyToMessageID != nil {
		getReplyPreview := `
		select reply.id, reply.user_id, reply.sticker_id,
				case when reply.deleted_at is not null or exists (
					select 1 from message_hidden_for_user hidden
					where hidden.message_id = reply.id and hidden.user_id = $3
				) then null else ` + attachmentSummary("reply") + ` end,
				(reply.deleted_at is not null or exists (
					select 1 from message_hidden_for_user hidden
					where hidden.message_id = reply.id and hidden.user_id = $3
				)) as is_deleted
			from message reply
			where reply.id = $1 and reply.chat_id = $2 and reply.deleted_at is null
				and ($4 <> 'channel' or reply.reply_to_message_id is null)
			for share of reply
		`
		preview := &models.MessageReplyPreview{}
		err = tx.QueryRow(ctx, getReplyPreview, *replyToMessageID, chatID, userID, chatType).Scan(
			&preview.ID,
			&preview.UserID,
			&preview.StickerID,
			&preview.Content,
			&preview.IsDeleted,
		)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, false, models.ErrMessageNotFound
		}

		if err != nil {
			r.log.ErrorContext(ctx, "CreateMessage failed", logger.Error(err))

			return nil, false, apperrors.WrapDatabase(err)
		}
		replyPreview = preview
	}

	var msgDB MessageDB
	var insertedReplyToID string
	const insertMessage = `
		insert into message (user_id, chat_id, reply_to_message_id, sticker_id, content, type, created_at, updated_at)
		select $1, $2, $3, $4, $5, $6, stamp.ts, stamp.ts
		from (select case when $7 = 'channel' then clock_timestamp() else now() end as ts) stamp
		returning id, user_id, chat_id, coalesce(reply_to_message_id::text, ''), sticker_id,
			content, is_edited, is_read, type, created_at, updated_at
	`
	err = tx.QueryRow(ctx, insertMessage, userID, chatID, replyToMessageID, stickerID, content, messageType, chatType).Scan(&msgDB.ID, &msgDB.UserID, &msgDB.ChatID, &insertedReplyToID, &msgDB.StickerID, &msgDB.Content, &msgDB.IsEdited, &msgDB.IsRead, &msgDB.Type, &msgDB.CreatedAt, &msgDB.UpdatedAt)
	if err != nil {
		r.log.ErrorContext(ctx, "CreateMessage failed", logger.Error(err))

		return nil, false, apperrors.WrapDatabase(err)
	}
	if insertedReplyToID != "" {
		id, parseErr := uuid.Parse(insertedReplyToID)
		if parseErr != nil {
			r.log.ErrorContext(ctx, "CreateMessage failed", logger.Error(parseErr))
			return nil, false, apperrors.WrapDatabase(parseErr)
		}
		msgDB.ReplyToMessageID = &id
	}

	var attachments []models.Attachment
	if submission != nil {
		attachments, err = attachUploads(ctx, tx, userID, chatID, msgDB.ID, submission)
		if err != nil {
			return nil, false, err
		}
	}
	if err = tx.Commit(ctx); err != nil {
		r.log.ErrorContext(ctx, "CreateMessage failed", logger.Error(err))

		return nil, false, apperrors.WrapDatabase(err)
	}

	msg := MessageDBToModel(&msgDB)
	msg.ReplyTo = replyPreview
	msg.Attachments = attachments
	return &msg, true, nil
}

func (r *ChatRepositoryImpl) MarkMessageRead(ctx context.Context, userID, chatID, messageID uuid.UUID) (bool, error) {
	r.log.DebugContext(ctx, "database operation", logger.KeyOperation, "MarkMessageRead", slog.Any(logger.KeyTargetID, userID), slog.Any(logger.KeyChatID, chatID), slog.Any(logger.KeyMessageID, messageID))

	const markRead = `
		with boundary as (
			select created_at, id
			from message
			where id = $3
				and chat_id = $2
				and user_id <> $1
				and deleted_at is null
		)
		update message m
		set is_read = true
		from boundary b
		where m.chat_id = $2
			and m.user_id <> $1
			and m.deleted_at is null
			and m.is_read = false
			and (m.created_at, m.id) <= (b.created_at, b.id)
			and exists (
				select 1
				from user_in_chat member
				join chat c on c.id = member.chat_id and c.deleted_at is null and c.type <> 'channel'
				where member.user_id = $1
					and member.chat_id = $2
					and member.deleted_at is null
			)
		returning m.id
	`
	var updatedID uuid.UUID
	err := r.pool.QueryRow(ctx, markRead, userID, chatID, messageID).Scan(&updatedID)
	if err == nil {
		return true, nil
	}

	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}

	return false, apperrors.WrapDatabase(err)
}

func (r *ChatRepositoryImpl) GetMessageAuthor(ctx context.Context, chatID, messageID uuid.UUID) (uuid.UUID, error) {
	r.log.DebugContext(ctx, "database operation", logger.KeyOperation, "GetMessageAuthor", slog.Any(logger.KeyChatID, chatID), slog.Any(logger.KeyMessageID, messageID))

	const findMessage = `
		select user_id
		from message
		where id = $1 and chat_id = $2 and deleted_at is null
	`
	var authorID uuid.UUID
	err := r.pool.QueryRow(ctx, findMessage, messageID, chatID).Scan(&authorID)
	if errors.Is(err, pgx.ErrNoRows) {
		return uuid.Nil, models.ErrMessageNotFound
	}

	if err != nil {
		r.log.ErrorContext(ctx, "GetMessageAuthor failed", logger.Error(err))

		return uuid.Nil, apperrors.WrapDatabase(err)
	}

	return authorID, nil
}

const lockMessageForUser = `
	select m.id, m.user_id, m.chat_id, m.reply_to_message_id, m.sticker_id,
		m.content, m.is_edited, m.is_read, m.type, m.created_at, m.updated_at,
		m.deleted_at,
		(m.deleted_at is not null or exists (
			select 1 from message_hidden_for_user hidden
			where hidden.message_id = m.id and hidden.user_id = $1
		)) as is_deleted,
		(m.deleted_at is null and exists (
			select 1 from message_hidden_for_user hidden
			where hidden.message_id = m.id and hidden.user_id = $1
		)) as deleted_for_me
	from message m
	join chat c on c.id = m.chat_id and c.deleted_at is null
	join user_in_chat member on member.chat_id = c.id
		and member.user_id = $1 and member.deleted_at is null
	where m.id = $3 and m.chat_id = $2
	for update of m
`

func scanMessageRow(row pgx.Row) (*MessageDB, error) {
	var db MessageDB
	err := row.Scan(
		&db.ID, &db.UserID, &db.ChatID, &db.ReplyToMessageID, &db.StickerID,
		&db.Content, &db.IsEdited, &db.IsRead, &db.Type, &db.CreatedAt, &db.UpdatedAt,
		&db.DeletedAt, &db.IsDeleted, &db.DeletedForMe,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, models.ErrMessageNotFound
	}
	if err != nil {
		return nil, apperrors.WrapDatabase(err)
	}
	return &db, nil
}

func (r *ChatRepositoryImpl) UpdateMessage(
	ctx context.Context,
	userID, chatID, messageID uuid.UUID,
	content string,
) (*models.Message, bool, error) {
	r.log.DebugContext(ctx, "database operation", logger.KeyOperation, "UpdateMessage", slog.Any(logger.KeyTargetID, userID), slog.Any(logger.KeyChatID, chatID), slog.Any(logger.KeyMessageID, messageID))

	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return nil, false, apperrors.WrapDatabase(err)
	}
	defer tx.Rollback(ctx)

	db, err := scanMessageRow(tx.QueryRow(ctx, lockMessageForUser, userID, chatID, messageID))
	if err != nil {
		return nil, false, err
	}
	if db.UserID != userID {
		return nil, false, models.ErrChatPermissionDenied
	}
	if db.IsDeleted {
		return nil, false, models.ErrMessageNotFound
	}
	if (db.Type != "text" && db.Type != "attachment") || (db.Type == "text" && strings.TrimSpace(content) == "") {
		return nil, false, models.ErrInvalidChatOperation
	}
	if db.Type == "attachment" {
		var hasVoice bool
		if err := tx.QueryRow(ctx, `select exists (
			select 1 from attachment where message_id = $1
			and deleted_at is null and metadata->>'kind' = 'voice'
		)`, messageID).Scan(&hasVoice); err != nil {
			return nil, false, apperrors.WrapDatabase(err)
		}
		if hasVoice {
			return nil, false, models.ErrInvalidChatOperation
		}
	}
	if (db.Content == nil && content == "") || (db.Content != nil && *db.Content == content) {
		if err := tx.Commit(ctx); err != nil {
			return nil, false, apperrors.WrapDatabase(err)
		}
		message := MessageDBToModel(db)
		items := []models.Message{message}
		return &items[0], false, r.loadAttachments(ctx, items)
	}

	const saveEdit = `insert into message_edit (message_id, content) values ($1, $2)`
	if db.Content != nil && *db.Content != "" {
		if _, err := tx.Exec(ctx, saveEdit, messageID, *db.Content); err != nil {
			return nil, false, apperrors.WrapDatabase(err)
		}
	}

	const updateMessage = `
		update message
		set content = $3, is_edited = true, updated_at = now()
		where id = $1 and chat_id = $2 and deleted_at is null
		returning id, user_id, chat_id, reply_to_message_id, sticker_id,
			content, is_edited, is_read, type, created_at, updated_at
	`
	var updated MessageDB
	err = tx.QueryRow(ctx, updateMessage, messageID, chatID, content).Scan(
		&updated.ID, &updated.UserID, &updated.ChatID, &updated.ReplyToMessageID, &updated.StickerID,
		&updated.Content, &updated.IsEdited, &updated.IsRead, &updated.Type, &updated.CreatedAt, &updated.UpdatedAt,
	)
	if err != nil {
		return nil, false, apperrors.WrapDatabase(err)
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, false, apperrors.WrapDatabase(err)
	}

	items := []models.Message{MessageDBToModel(&updated)}
	return &items[0], true, r.loadAttachments(ctx, items)
}

func (r *ChatRepositoryImpl) DeleteMessage(
	ctx context.Context,
	userID, chatID, messageID uuid.UUID,
	scope string,
) (*models.Message, bool, error) {
	r.log.DebugContext(ctx, "database operation", logger.KeyOperation, "DeleteMessage", slog.Any(logger.KeyTargetID, userID), slog.Any(logger.KeyChatID, chatID), slog.Any(logger.KeyMessageID, messageID), slog.String("scope", scope))

	if scope != models.MessageDeleteScopeMe && scope != models.MessageDeleteScopeEveryone {
		return nil, false, models.ErrInvalidChatOperation
	}

	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return nil, false, apperrors.WrapDatabase(err)
	}
	defer tx.Rollback(ctx)

	db, err := scanMessageRow(tx.QueryRow(ctx, lockMessageForUser, userID, chatID, messageID))
	if err != nil {
		return nil, false, err
	}
	if scope == models.MessageDeleteScopeEveryone && db.UserID != userID {
		return nil, false, models.ErrChatPermissionDenied
	}
	if db.IsDeleted {
		if err := tx.Commit(ctx); err != nil {
			return nil, false, apperrors.WrapDatabase(err)
		}
		message := MessageDBToModel(db)
		message.Content = nil
		message.StickerID = nil
		return &message, false, nil
	}

	if scope == models.MessageDeleteScopeMe {
		const hideForUser = `
			insert into message_hidden_for_user (message_id, user_id)
			values ($1, $2)
			on conflict (message_id, user_id) do nothing
		`
		if _, err := tx.Exec(ctx, hideForUser, messageID, userID); err != nil {
			return nil, false, apperrors.WrapDatabase(err)
		}
		db.IsDeleted = true
		db.DeletedForMe = true
		db.Content = nil
		db.StickerID = nil
	} else {
		const deleteForEveryone = `
			update message
			set deleted_at = now(), updated_at = now()
			where id = $1 and chat_id = $2 and deleted_at is null
			returning deleted_at, updated_at
		`
		if err := tx.QueryRow(ctx, deleteForEveryone, messageID, chatID).Scan(&db.DeletedAt, &db.UpdatedAt); err != nil {
			return nil, false, apperrors.WrapDatabase(err)
		}
		db.IsDeleted = true
		if db.Type == "attachment" {
			if _, err := tx.Exec(ctx, "update attachment set deleted_at=now() where message_id=$1 and deleted_at is null", messageID); err != nil {
				return nil, false, apperrors.WrapDatabase(err)
			}
		}
		db.DeletedForMe = false
		db.Content = nil
		db.StickerID = nil
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, false, apperrors.WrapDatabase(err)
	}

	message := MessageDBToModel(db)
	return &message, true, nil
}
