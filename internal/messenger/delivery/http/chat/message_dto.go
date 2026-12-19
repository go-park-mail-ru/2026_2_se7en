package chat

import (
	"time"

	"github.com/go-park-mail-ru/2026_2_se7en/internal/infrastructure/http/httperrors"
	"github.com/go-park-mail-ru/2026_2_se7en/internal/messenger/delivery/http/validation"
	"github.com/google/uuid"
)

type CreateMessageRequest struct {
	ReplyToMessageID *uuid.UUID `json:"reply_to_message_id,omitempty" format:"uuid"`
	StickerID        *uuid.UUID `json:"sticker_id,omitempty" format:"uuid"`
	Content          *string    `json:"content,omitempty"`
	Type             string     `json:"type" `
}

type UpdateMessageRequest struct {
	Content string `json:"content"`
}

func (r *UpdateMessageRequest) IsValid() []httperrors.ErrorDetail {
	if detail := validation.ValidateMessageFields("text", &r.Content, nil); detail != nil {
		return []httperrors.ErrorDetail{*detail}
	}
	return nil
}

type MessageResponse struct {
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

type MessageReplyResponse struct {
	ID        uuid.UUID  `json:"id" format:"uuid"`
	UserID    *uuid.UUID `json:"user_id,omitempty" format:"uuid"`
	Nickname  string     `json:"nickname,omitempty"`
	StickerID *uuid.UUID `json:"sticker_id,omitempty" format:"uuid"`
	Content   *string    `json:"content"`
	IsDeleted *bool      `json:"is_deleted,omitempty"`
}

type MessageAuthorResponse struct {
	UserID    uuid.UUID `json:"user_id" format:"uuid"`
	Nickname  string    `json:"nickname"`
	FirstName string    `json:"first_name"`
	LastName  *string   `json:"last_name,omitempty"`
	IconURL   *string   `json:"icon_url,omitempty"`
}

type ListMessagesResponse struct {
	Items         []MessageResponse `json:"items"`
	FirstUnreadID *uuid.UUID        `json:"first_unread_id,omitempty"`
	HasMore       bool              `json:"has_more,omitempty"`
}
