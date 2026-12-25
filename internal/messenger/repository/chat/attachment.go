package chat

import (
	"context"
	"errors"
	"github.com/mailru/easyjson"
	"time"

	"github.com/go-park-mail-ru/2026_2_se7en/internal/apperrors"
	"github.com/go-park-mail-ru/2026_2_se7en/internal/messenger/models"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

var ErrAttachmentConflict = errors.New("attachment request conflicts with an existing operation")

func (r *ChatRepositoryImpl) ReserveAttachment(ctx context.Context, user, chat, id uuid.UUID) error {
	detail, err := r.GetChat(ctx, user, chat)
	if err != nil {
		return err
	}
	if detail.Chat.Type == string(models.ChatTypeChannel) && detail.Role != string(models.ChatRoleCreator) && detail.Role != string(models.ChatRoleAdmin) {
		return models.ErrChatPermissionDenied
	}
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return apperrors.WrapDatabase(err)
	}
	defer tx.Rollback(ctx)
	if _, err = tx.Exec(ctx, "select pg_advisory_xact_lock(hashtextextended($1, 0))", user.String()); err != nil {
		return apperrors.WrapDatabase(err)
	}
	var count int
	var size int64
	if err = tx.QueryRow(ctx, `select count(*), coalesce(sum(coalesce((metadata->>'size_bytes')::bigint, 104857600)),0)
 from attachment_upload where user_id=$1 and expires_at>now()`, user).Scan(&count, &size); err != nil {
		return apperrors.WrapDatabase(err)
	}
	if count >= 30 || size+(100<<20) > 500<<20 {
		return ErrAttachmentConflict
	}
	if _, err = tx.Exec(ctx, "insert into attachment_upload(id,user_id,chat_id) values ($1,$2,$3)", id, user, chat); err != nil {
		return apperrors.WrapDatabase(err)
	}
	return apperrors.WrapDatabase(tx.Commit(ctx))
}

func (r *ChatRepositoryImpl) FinishAttachment(ctx context.Context, data models.Attachment) error {
	raw, err := easyjson.Marshal(data)
	if err != nil {
		return err
	}
	tag, err := r.pool.Exec(ctx, "update attachment_upload set metadata=$2 || jsonb_build_object('preview_size',$3::bigint) where id=$1 and expires_at>now()", data.ID, raw, data.PreviewSize)
	if err != nil {
		return apperrors.WrapDatabase(err)
	}
	if tag.RowsAffected() != 1 {
		return models.ErrInvalidChatOperation
	}
	return nil
}

func (r *ChatRepositoryImpl) ExpireAttachment(ctx context.Context, id uuid.UUID) {
	_, _ = r.pool.Exec(ctx, "update attachment_upload set expires_at=now() where id=$1 and metadata is null", id)
}

func (r *ChatRepositoryImpl) CreateAttachmentMessage(ctx context.Context, user, chat uuid.UUID, request models.AttachmentSubmission) (*models.Message, bool, error) {
	return r.createMessage(ctx, user, chat, request.ReplyID, nil, request.Content, "attachment", &request)
}

func (r *ChatRepositoryImpl) findAttachmentRequest(ctx context.Context, tx pgx.Tx, user, chat uuid.UUID, request *models.AttachmentSubmission) (uuid.UUID, error) {
	if _, err := tx.Exec(ctx, "select pg_advisory_xact_lock(hashtextextended($1, 1))", user.String()+chat.String()+request.ClientID.String()); err != nil {
		return uuid.Nil, apperrors.WrapDatabase(err)
	}
	raw, _ := easyjson.Marshal(request)
	var id uuid.UUID
	var matches bool
	err := tx.QueryRow(ctx, "select id, attachment_request=$4::jsonb from message where user_id=$1 and chat_id=$2 and client_message_id=$3", user, chat, request.ClientID, raw).Scan(&id, &matches)
	if errors.Is(err, pgx.ErrNoRows) {
		return uuid.Nil, nil
	}
	if err != nil {
		return uuid.Nil, apperrors.WrapDatabase(err)
	}
	if !matches {
		return uuid.Nil, ErrAttachmentConflict
	}
	return id, nil
}

func attachUploads(ctx context.Context, tx pgx.Tx, user, chat, message uuid.UUID, request *models.AttachmentSubmission) ([]models.Attachment, error) {
	var attachments []models.Attachment
	var total int64
	for position, id := range request.Uploads {
		var raw []byte
		err := tx.QueryRow(ctx, `delete from attachment_upload where id=$1 and user_id=$2 and chat_id=$3
   and expires_at>now() and metadata is not null returning metadata`, id, user, chat).Scan(&raw)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, models.ErrInvalidChatOperation
		}
		if err != nil {
			return nil, apperrors.WrapDatabase(err)
		}
		var data models.Attachment
		if err = easyjson.Unmarshal(raw, &data); err != nil {
			return nil, err
		}
		total += data.SizeBytes
		if total > 150<<20 || ((data.Kind == "document" || data.Kind == "voice") && len(request.Uploads) != 1) {
			return nil, models.ErrInvalidChatOperation
		}
		if _, err = tx.Exec(ctx, "insert into attachment(id,file_id,message_id,position,metadata) values ($1,$1,$2,$3,$4)", id, message, position, raw); err != nil {
			return nil, apperrors.WrapDatabase(err)
		}
		data.SetURLs(chat)
		attachments = append(attachments, data)
	}
	raw, _ := easyjson.Marshal(request)
	if _, err := tx.Exec(ctx, "update message set client_message_id=$2, attachment_request=$3 where id=$1", message, request.ClientID, raw); err != nil {
		return nil, apperrors.WrapDatabase(err)
	}
	return attachments, nil
}

func (r *ChatRepositoryImpl) loadAttachments(ctx context.Context, messages []models.Message) error {
	byID := map[uuid.UUID]*models.Message{}
	var ids []uuid.UUID
	for i := range messages {
		m := &messages[i]
		if m.Type == "attachment" && !m.IsDeleted {
			ids = append(ids, m.ID)
			byID[m.ID] = m
		}
	}
	if len(ids) == 0 {
		return nil
	}
	rows, err := r.pool.Query(ctx, "select message_id,metadata from attachment where message_id=any($1) and metadata is not null and deleted_at is null order by position", ids)
	if err != nil {
		return apperrors.WrapDatabase(err)
	}
	defer rows.Close()
	for rows.Next() {
		var id uuid.UUID
		var a models.Attachment
		if err := rows.Scan(&id, &a); err != nil {
			return apperrors.WrapDatabase(err)
		}
		m := byID[id]
		a.SetURLs(m.ChatID)
		m.Attachments = append(m.Attachments, a)
	}
	return apperrors.WrapDatabase(rows.Err())
}

func voiceSummary(alias string) string {
	return `case when ` + alias + `.type='attachment' and exists (
  select 1 from attachment a where a.message_id=` + alias + `.id
  and a.deleted_at is null and a.metadata->>'kind'='voice'
 ) then 'Голосовое сообщение' else ` + alias + `.content end`
}

// The caller supplies one of the fixed aliases in the message queries.
func attachmentSummary(alias string) string {
	return `coalesce(nullif(` + alias + `.content,''),case when ` + alias + `.type='attachment' then
 (select case
  when count(*)>1 then 'Альбом · '||count(*)|| case when count(*) between 2 and 4 then ' файла' else ' файлов' end
  when max(a.metadata->>'kind')='image' then 'Фото'
  when max(a.metadata->>'kind')='video' then 'Видео'
  when max(a.metadata->>'kind')='voice' then 'Голосовое сообщение'
  else coalesce(max(a.metadata->>'name'),'Вложение') end
  from attachment a where a.message_id=` + alias + `.id and a.deleted_at is null and a.metadata is not null)
 end)`
}

const visibleAttachments = `from attachment a join message m on m.id=a.message_id
 join chat c on c.id=m.chat_id
 left join user_in_chat member on member.chat_id=c.id and member.user_id=$1 and member.deleted_at is null
 where c.id=$2 and c.deleted_at is null and m.deleted_at is null and a.deleted_at is null and a.metadata is not null
 and (member.id is not null or (c.type='channel' and c.is_public))
 and (c.type<>'channel' or m.reply_to_message_id is null)
 and not exists(select 1 from message_hidden_for_user h where h.message_id=m.id and h.user_id=$1)`

func (r *ChatRepositoryImpl) GetVisibleAttachment(ctx context.Context, user, chat, id uuid.UUID) (models.Attachment, error) {
	var raw []byte
	err := r.pool.QueryRow(ctx, "select a.metadata "+visibleAttachments+" and a.id=$3", user, chat, id).Scan(&raw)
	if errors.Is(err, pgx.ErrNoRows) {
		return models.Attachment{}, models.ErrMessageNotFound
	}
	if err != nil {
		return models.Attachment{}, apperrors.WrapDatabase(err)
	}
	var a models.Attachment

	if err = easyjson.Unmarshal(raw, &a); err != nil {
		return a, err
	}
	var extra models.AttachmentStoredPreview
	if err = easyjson.Unmarshal(raw, &extra); err != nil {
		return a, err
	}
	a.PreviewSize = extra.PreviewSize
	return a, nil
}

func (r *ChatRepositoryImpl) ListVisibleAttachments(ctx context.Context, user, chat uuid.UUID, kind string, cursor *uuid.UUID, limit int) ([]models.Attachment, error) {
	if _, err := r.GetChat(ctx, user, chat); err != nil {
		return nil, err
	}
	rows, err := r.pool.Query(ctx, `select a.metadata,m.id,m.created_at `+visibleAttachments+`
 and (case $3::text
 when 'file' then a.metadata->>'kind'='document'
 when 'media' then a.metadata->>'kind' in ('image','video')
 when 'voice' then a.metadata->>'kind'='voice'
 else false end)
 and ($4::uuid is null or (m.created_at,m.id,-a.position) < (
 select cm.created_at,cm.id,-ca.position from attachment ca join message cm on cm.id=ca.message_id
 where ca.id=$4 and cm.chat_id=$2))
 order by m.created_at desc,m.id desc,a.position limit $5`, user, chat, kind, cursor, limit)
	if err != nil {
		return nil, apperrors.WrapDatabase(err)
	}
	defer rows.Close()
	items := make([]models.Attachment, 0, limit)
	for rows.Next() {
		var a models.Attachment
		var messageID uuid.UUID
		var createdAt time.Time
		if err := rows.Scan(&a, &messageID, &createdAt); err != nil {
			return nil, apperrors.WrapDatabase(err)
		}
		if kind == "voice" {
			a.MessageID = &messageID
			a.CreatedAt = &createdAt
		}
		a.SetURLs(chat)
		items = append(items, a)
	}
	return items, apperrors.WrapDatabase(rows.Err())
}

func (r *ChatRepositoryImpl) PurgeAttachments(ctx context.Context, remove func(context.Context, uuid.UUID) error) error {
	rows, err := r.pool.Query(ctx, `select id,false from attachment_upload where expires_at<=now()
 union all select a.file_id,true from attachment a join message m on m.id=a.message_id join chat c on c.id=m.chat_id
 where (a.deleted_at is not null or m.deleted_at is not null or c.deleted_at is not null) and a.metadata is not null limit 100`)
	if err != nil {
		return err
	}
	type item struct {
		id        uuid.UUID
		published bool
	}
	items, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (item, error) {
		var i item
		err := row.Scan(&i.id, &i.published)
		return i, err
	})
	if err != nil {
		return err
	}
	var cleanupErrors error
	for _, i := range items {
		if err := remove(ctx, i.id); err != nil {
			cleanupErrors = errors.Join(cleanupErrors, err)
			continue
		}
		query := "delete from attachment_upload where id=$1 and expires_at<=now()"
		if i.published {
			query = "update attachment set metadata=null where file_id=$1"
		}
		if _, err := r.pool.Exec(ctx, query, i.id); err != nil {
			cleanupErrors = errors.Join(cleanupErrors, err)
		}
	}
	return cleanupErrors
}
