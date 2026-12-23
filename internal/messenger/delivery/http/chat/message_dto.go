package chat

import (
	"github.com/go-park-mail-ru/2026_2_se7en/internal/messenger/models"
	"time"
	"unicode/utf8"

	"github.com/go-park-mail-ru/2026_2_se7en/internal/infrastructure/http/httperrors"
	"github.com/go-park-mail-ru/2026_2_se7en/internal/messenger/delivery/http/validation"
	"github.com/google/uuid"
)

//easyjson:json
type CreateMessageRequest struct {
	UploadIDs        []uuid.UUID `json:"upload_ids,omitempty"`
	ClientMessageID  uuid.UUID   `json:"client_message_id,omitempty"`
	ReplyToMessageID *uuid.UUID  `json:"reply_to_message_id,omitempty" format:"uuid"`
	StickerID        *uuid.UUID  `json:"sticker_id,omitempty" format:"uuid"`
	Content          *string     `json:"content,omitempty"`
	Type             string      `json:"type" `
}

//easyjson:json
type UpdateMessageRequest struct {
	AttachmentCaption bool   `json:"attachment_caption,omitempty"`
	Content           string `json:"content"`
}

func (r *UpdateMessageRequest) IsValid() []httperrors.ErrorDetail {
	if !r.AttachmentCaption {
		if detail := validation.ValidateMessageFields("text", &r.Content, nil); detail != nil {
			return []httperrors.ErrorDetail{*detail}
		}
		return nil
	}

	if utf8.RuneCountInString(r.Content) > validation.MaxMessageContentLen {
		return []httperrors.ErrorDetail{{Field: "content", Reason: "Content must be at most 4096 characters"}}
	}
	return nil
}

//easyjson:json
type MessageResponse struct {
	Attachments   []models.Attachment    `json:"attachments,omitempty"`
	ChatName      string                 `json:"chat_name,omitempty"`
	ID            uuid.UUID              `json:"id" format:"uuid"`
	UserID        uuid.UUID              `json:"user_id" format:"uuid"`
	ChatID        uuid.UUID              `json:"chat_id" format:"uuid"`
	ReplyTo       *MessageReplyResponse  `json:"reply_to,omitempty"`
	StickerID     *uuid.UUID             `json:"sticker_id,omitempty" format:"uuid"`
	Content       *string                `json:"content,omitempty"`
	IsEdited      bool                   `json:"is_edited"`
	IsRead        bool                   `json:"is_read"`
	IsDeleted     bool                   `json:"is_deleted"`
	DeletedForMe  bool                   `json:"deleted_for_me"`
	ViewsCount    int                    `json:"views_count"`
	CommentsCount int                    `json:"comments_count,omitempty"`
	Author        *MessageAuthorResponse `json:"author,omitempty"`
	Type          string                 `json:"type"`
	CreatedAt     time.Time              `json:"created_at" format:"date-time"`
	UpdatedAt     time.Time              `json:"updated_at" format:"date-time"`
}

//easyjson:json
type MessageReplyResponse struct {
	ID        uuid.UUID  `json:"id" format:"uuid"`
	UserID    *uuid.UUID `json:"user_id,omitempty" format:"uuid"`
	Nickname  string     `json:"nickname,omitempty"`
	StickerID *uuid.UUID `json:"sticker_id,omitempty" format:"uuid"`
	Content   *string    `json:"content"`
	IsDeleted *bool      `json:"is_deleted,omitempty"`
}

//easyjson:json
type MessageAuthorResponse struct {
	UserID    uuid.UUID `json:"user_id" format:"uuid"`
	Nickname  string    `json:"nickname"`
	FirstName string    `json:"first_name"`
	LastName  *string   `json:"last_name,omitempty"`
	IconURL   *string   `json:"icon_url,omitempty"`
}

//easyjson:json
type InitialWindowResponse struct {
	ListMessagesResponse
	ContextIncluded bool `json:"context_included"`
	HasMoreOlder    bool `json:"has_more_older"`
	HasMoreNewer    bool `json:"has_more_newer"`
}

//easyjson:json
type ListMessagesResponse struct {
	Items         []MessageResponse `json:"items"`
	FirstUnreadID *uuid.UUID        `json:"first_unread_id,omitempty"`
	HasMore       bool              `json:"has_more,omitempty"`
}
