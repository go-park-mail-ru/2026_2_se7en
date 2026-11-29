package chat

import (
	"context"
	"errors"
	"log/slog"

	"github.com/go-park-mail-ru/2026_2_se7en/internal/models"
	"github.com/go-park-mail-ru/2026_2_se7en/internal/tools/logger"
	"github.com/go-park-mail-ru/2026_2_se7en/internal/usecase/apperrors"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

func (r *ChatRepositoryImpl) MessageExists(ctx context.Context, chatID, messageID uuid.UUID) (bool, error) {
	r.log.DebugContext(ctx, "database operation", logger.KeyOperation, "MessageExists", slog.Any(logger.KeyChatID, chatID), slog.Any(logger.KeyMessageID, messageID))

	const query = `
		select exists (
			select 1 from message
			where id = $1 and chat_id = $2 and deleted_at is null
		)
	`
	var exists bool
	err := r.pool.QueryRow(ctx, query, messageID, chatID).Scan(&exists)
	return exists, apperrors.WrapDatabase(err)
}

func (r *ChatRepositoryImpl) GetListMessages(ctx context.Context, userID, chatID uuid.UUID, limit int, before *uuid.UUID) ([]models.Message, error) {
	r.log.DebugContext(ctx, "database operation", logger.KeyOperation, "GetListMessages", slog.Any(logger.KeyTargetID, userID), slog.Any(logger.KeyChatID, chatID))

	const queryWithoutBefore = `
		select m.id, m.user_id, m.chat_id, coalesce(m.reply_to_message_id::text, ''), m.sticker_id,
			case when m.deleted_at is not null or exists (
				select 1 from message_hidden_for_user hidden
				where hidden.message_id = m.id and hidden.user_id = $3
			) then null else m.content end,
			m.is_edited, m.is_read, m.type, m.created_at, m.updated_at, m.deleted_at,
			(m.deleted_at is not null or exists (
				select 1 from message_hidden_for_user hidden
				where hidden.message_id = m.id and hidden.user_id = $3
			)) as is_deleted,
			(m.deleted_at is null and exists (
				select 1 from message_hidden_for_user hidden
				where hidden.message_id = m.id and hidden.user_id = $3
			)) as deleted_for_me,
			coalesce(reply.id::text, ''), coalesce(reply.user_id::text, ''),
			coalesce(reply_profile.nickname, ''),
			case when reply.deleted_at is not null or exists (
				select 1 from message_hidden_for_user hidden
				where hidden.message_id = reply.id and hidden.user_id = $3
			) then null else reply.content end,
			(reply.deleted_at is not null or exists (
				select 1 from message_hidden_for_user hidden
				where hidden.message_id = reply.id and hidden.user_id = $3
			)) as reply_is_deleted
		from message m
		left join message reply on reply.id = m.reply_to_message_id and reply.chat_id = m.chat_id
		left join profile reply_profile on reply_profile.user_id = reply.user_id
		where m.chat_id = $1
			and exists (
				select 1 from user_in_chat member
				join chat c on c.id = member.chat_id and c.deleted_at is null
				join app_user actor on actor.id = member.user_id and actor.deleted_at is null
				where member.chat_id = $1 and member.user_id = $3
					and member.deleted_at is null
			)
		order by m.created_at desc, m.id desc
		limit $2
	`
	const queryWithBefore = `
		select m.id, m.user_id, m.chat_id, coalesce(m.reply_to_message_id::text, ''), m.sticker_id,
			case when m.deleted_at is not null or exists (
				select 1 from message_hidden_for_user hidden
				where hidden.message_id = m.id and hidden.user_id = $4
			) then null else m.content end,
			m.is_edited, m.is_read, m.type, m.created_at, m.updated_at, m.deleted_at,
			(m.deleted_at is not null or exists (
				select 1 from message_hidden_for_user hidden
				where hidden.message_id = m.id and hidden.user_id = $4
			)) as is_deleted,
			(m.deleted_at is null and exists (
				select 1 from message_hidden_for_user hidden
				where hidden.message_id = m.id and hidden.user_id = $4
			)) as deleted_for_me,
			coalesce(reply.id::text, ''), coalesce(reply.user_id::text, ''),
			coalesce(reply_profile.nickname, ''),
			case when reply.deleted_at is not null or exists (
				select 1 from message_hidden_for_user hidden
				where hidden.message_id = reply.id and hidden.user_id = $4
			) then null else reply.content end,
			(reply.deleted_at is not null or exists (
				select 1 from message_hidden_for_user hidden
				where hidden.message_id = reply.id and hidden.user_id = $4
			)) as reply_is_deleted
		from message m
		left join message reply on reply.id = m.reply_to_message_id and reply.chat_id = m.chat_id
		left join profile reply_profile on reply_profile.user_id = reply.user_id
		where m.chat_id = $1
			and exists (
				select 1 from user_in_chat member
				join chat c on c.id = member.chat_id and c.deleted_at is null
				join app_user actor on actor.id = member.user_id and actor.deleted_at is null
				where member.chat_id = $1 and member.user_id = $4
					and member.deleted_at is null
			)
			and (m.created_at, m.id) < (
				select created_at, id from message where id = $3
			)
		order by m.created_at desc, m.id desc
		limit $2
	`
	var rows pgx.Rows
	var err error
	if before == nil {
		rows, err = r.pool.Query(ctx, queryWithoutBefore, chatID, limit, userID)
	} else {
		rows, err = r.pool.Query(ctx, queryWithBefore, chatID, limit, *before, userID)
	}

	if err != nil {
		r.log.ErrorContext(ctx, "GetListMessages failed", logger.Error(err))

		return nil, apperrors.WrapDatabase(err)
	}

	defer rows.Close()
	items := make([]models.Message, 0)
	for rows.Next() {
		var db MessageDB
		var messageReplyID, replyID, replyUserID, replyNickname string
		var replyContent *string
		var replyIsDeleted bool
		err = rows.Scan(
			&db.ID, &db.UserID, &db.ChatID, &messageReplyID, &db.StickerID,
			&db.Content, &db.IsEdited, &db.IsRead, &db.Type, &db.CreatedAt, &db.UpdatedAt,
			&db.DeletedAt, &db.IsDeleted, &db.DeletedForMe,
			&replyID, &replyUserID, &replyNickname, &replyContent, &replyIsDeleted,
		)
		if err != nil {
			r.log.ErrorContext(ctx, "GetListMessages failed", logger.Error(err))

			return nil, apperrors.WrapDatabase(err)
		}

		if messageReplyID != "" {
			id, parseErr := uuid.Parse(messageReplyID)
			if parseErr != nil {
				r.log.ErrorContext(ctx, "GetListMessages failed", logger.Error(parseErr))
				return nil, apperrors.WrapDatabase(parseErr)
			}
			db.ReplyToMessageID = &id
		}
		message := MessageDBToModel(&db)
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
				Nickname:  replyNickname,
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
	return items, apperrors.WrapDatabase(err)
}

func (r *ChatRepositoryImpl) CreateMessage(ctx context.Context, userID, chatID uuid.UUID, replyToMessageID, stickerID *uuid.UUID, content *string, messageType string) (*models.Message, error) {
	r.log.DebugContext(ctx, "database operation", logger.KeyOperation, "CreateMessage", slog.Any(logger.KeyTargetID, userID), slog.Any(logger.KeyChatID, chatID))

	tx, err := r.pool.Begin(ctx)
	if err != nil {
		r.log.ErrorContext(ctx, "CreateMessage failed", logger.Error(err))

		return nil, apperrors.WrapDatabase(err)
	}

	defer tx.Rollback(ctx)
	var activeChatID uuid.UUID
	const findMemberChat = `
		select c.id
		from app_user a
		join user_in_chat uc on a.id = uc.user_id
		join chat_role r on uc.role_id = r.id
		join profile p on uc.user_id = p.user_id
		join chat c on uc.chat_id = c.id
		where a.id = $1
			and a.deleted_at is null
			and c.id = $2
			and c.deleted_at is null
			and uc.deleted_at is null
		for share of c
	`
	err = tx.QueryRow(ctx, findMemberChat, userID, chatID).Scan(&activeChatID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, apperrors.ErrChatNotFound
	}

	if err != nil {
		r.log.ErrorContext(ctx, "CreateMessage failed", logger.Error(err))

		return nil, apperrors.WrapDatabase(err)
	}

	var replyPreview *models.MessageReplyPreview
	if replyToMessageID != nil {
		const getReplyPreview = `
			select reply.id, reply.user_id, coalesce(reply_profile.nickname, 'Пользователь'),
				case when reply.deleted_at is not null or exists (
					select 1 from message_hidden_for_user hidden
					where hidden.message_id = reply.id and hidden.user_id = $3
				) then null else reply.content end,
				(reply.deleted_at is not null or exists (
					select 1 from message_hidden_for_user hidden
					where hidden.message_id = reply.id and hidden.user_id = $3
				)) as is_deleted
			from message reply
			left join profile reply_profile on reply_profile.user_id = reply.user_id
			where reply.id = $1 and reply.chat_id = $2 and reply.deleted_at is null
			for share of reply
		`
		preview := &models.MessageReplyPreview{}
		err = tx.QueryRow(ctx, getReplyPreview, *replyToMessageID, chatID, userID).Scan(
			&preview.ID,
			&preview.UserID,
			&preview.Nickname,
			&preview.Content,
			&preview.IsDeleted,
		)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, apperrors.ErrMessageNotFound
		}

		if err != nil {
			r.log.ErrorContext(ctx, "CreateMessage failed", logger.Error(err))

			return nil, apperrors.WrapDatabase(err)
		}
		replyPreview = preview
	}

	var msgDB MessageDB
	var insertedReplyToID string
	const insertMessage = `
		insert into message (user_id, chat_id, reply_to_message_id, sticker_id, content, type)
		values ($1, $2, $3, $4, $5, $6)
		returning id, user_id, chat_id, coalesce(reply_to_message_id::text, ''), sticker_id,
			content, is_edited, is_read, type, created_at, updated_at
	`
	err = tx.QueryRow(ctx, insertMessage, userID, chatID, replyToMessageID, stickerID, content, messageType).Scan(&msgDB.ID, &msgDB.UserID, &msgDB.ChatID, &insertedReplyToID, &msgDB.StickerID, &msgDB.Content, &msgDB.IsEdited, &msgDB.IsRead, &msgDB.Type, &msgDB.CreatedAt, &msgDB.UpdatedAt)
	if err != nil {
		r.log.ErrorContext(ctx, "CreateMessage failed", logger.Error(err))

		return nil, apperrors.WrapDatabase(err)
	}
	if insertedReplyToID != "" {
		id, parseErr := uuid.Parse(insertedReplyToID)
		if parseErr != nil {
			r.log.ErrorContext(ctx, "CreateMessage failed", logger.Error(parseErr))
			return nil, apperrors.WrapDatabase(parseErr)
		}
		msgDB.ReplyToMessageID = &id
	}

	if err = tx.Commit(ctx); err != nil {
		r.log.ErrorContext(ctx, "CreateMessage failed", logger.Error(err))

		return nil, apperrors.WrapDatabase(err)
	}

	msg := MessageDBToModel(&msgDB)
	msg.ReplyTo = replyPreview
	return &msg, nil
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
				join chat c on c.id = member.chat_id and c.deleted_at is null
				join app_user actor on actor.id = member.user_id and actor.deleted_at is null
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
		return uuid.Nil, apperrors.ErrMessageNotFound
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
		return nil, apperrors.ErrMessageNotFound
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
		return nil, false, apperrors.ErrChatPermissionDenied
	}
	if db.IsDeleted {
		return nil, false, apperrors.ErrMessageNotFound
	}
	if db.Type != "text" || db.Content == nil {
		return nil, false, apperrors.ErrInvalidChatOperation
	}
	if *db.Content == content {
		if err := tx.Commit(ctx); err != nil {
			return nil, false, apperrors.WrapDatabase(err)
		}
		message := MessageDBToModel(db)
		return &message, false, nil
	}

	const saveEdit = `insert into message_edit (message_id, content) values ($1, $2)`
	if _, err := tx.Exec(ctx, saveEdit, messageID, *db.Content); err != nil {
		return nil, false, apperrors.WrapDatabase(err)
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

	message := MessageDBToModel(&updated)
	return &message, true, nil
}

func (r *ChatRepositoryImpl) DeleteMessage(
	ctx context.Context,
	userID, chatID, messageID uuid.UUID,
	scope string,
) (*models.Message, bool, error) {
	r.log.DebugContext(ctx, "database operation", logger.KeyOperation, "DeleteMessage", slog.Any(logger.KeyTargetID, userID), slog.Any(logger.KeyChatID, chatID), slog.Any(logger.KeyMessageID, messageID), slog.String("scope", scope))

	if scope != models.MessageDeleteScopeMe && scope != models.MessageDeleteScopeEveryone {
		return nil, false, apperrors.ErrInvalidChatOperation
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
		return nil, false, apperrors.ErrChatPermissionDenied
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
