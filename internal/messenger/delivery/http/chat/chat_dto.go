package chat

import (
	"github.com/google/uuid"
	"time"
)

//easyjson:json
type ChatActivityPayload struct {
	ChatID     uuid.UUID            `json:"chat_id" format:"uuid"`
	NewMessage *ChatActivityMessage `json:"new_message,omitempty"`
}

//easyjson:json
type ChatActivityMessage struct {
	MessageID uuid.UUID `json:"message_id" format:"uuid"`
	UserID    uuid.UUID `json:"user_id" format:"uuid"`
}

//easyjson:json
type MessagePreviewResponse struct {
	UserID    uuid.UUID  `json:"user_id" format:"uuid"`
	IsRead    bool       `json:"is_read"`
	ID        uuid.UUID  `json:"id" format:"uuid"`
	StickerID *uuid.UUID `json:"sticker_id,omitempty" format:"uuid"`
	Content   *string    `json:"content,omitempty"`
	Type      string     `json:"type"`
	CreatedAt time.Time  `json:"created_at" format:"date-time"`
}

//easyjson:json
type ChatItemResponse struct {
	ID           uuid.UUID               `json:"id" format:"uuid"`
	IconID       *uuid.UUID              `json:"icon_id,omitempty" format:"uuid"`
	IconURL      *string                 `json:"icon_url,omitempty"`
	IsOnline     *bool                   `json:"is_online,omitempty"`
	Name         string                  `json:"name"`
	Description  *string                 `json:"description,omitempty"`
	Type         string                  `json:"type"`
	MembersCount int                     `json:"members_count"`
	CreatedAt    time.Time               `json:"created_at" format:"date-time"`
	UpdatedAt    time.Time               `json:"updated_at" format:"date-time"`
	LastMessage  *MessagePreviewResponse `json:"last_message,omitempty"`
	UnreadCount  int                     `json:"unread_count"`
	IsMuted      bool                    `json:"is_muted"`
}

//easyjson:json
type ListChatsResponse struct {
	Items         []ChatItemResponse `json:"items"`
	NextAfterTime *time.Time         `json:"next_after_time,omitempty" format:"date-time"`
	NextAfterID   *uuid.UUID         `json:"next_after_id,omitempty" format:"uuid"`
}

//easyjson:json
type ChatResponse struct {
	ID           uuid.UUID  `json:"id" format:"uuid"`
	IconID       *uuid.UUID `json:"icon_id,omitempty" format:"uuid"`
	IconURL      *string    `json:"icon_url,omitempty"`
	IsOnline     *bool      `json:"is_online,omitempty"`
	Name         string     `json:"name"`
	Description  *string    `json:"description,omitempty"`
	Type         string     `json:"type"`
	MembersCount int        `json:"members_count"`
	CreatedAt    time.Time  `json:"created_at" format:"date-time"`
	UpdatedAt    time.Time  `json:"updated_at" format:"date-time"`
	DeletedAt    *time.Time `json:"deleted_at,omitempty" format:"date-time"`
}

//easyjson:json
type SetChatMuteRequest struct {
	IsMuted *bool `json:"is_muted"`
}

//easyjson:json
type ChatMuteResponse struct {
	ChatID  uuid.UUID `json:"chat_id" format:"uuid"`
	IsMuted bool      `json:"is_muted"`
}

//easyjson:json
type ChatDetailResponse struct {
	IsMuted         bool          `json:"is_muted"`
	IsPublic        *bool         `json:"is_public,omitempty"`
	CommentsEnabled *bool         `json:"comments_enabled,omitempty"`
	IsSubscribed    *bool         `json:"is_subscribed,omitempty"`
	Link            string        `json:"link,omitempty"`
	Chat            *ChatResponse `json:"chat"`
	Role            string        `json:"role"`
}
