package chat

import (
	"time"

	"github.com/google/uuid"
)

type ChatDB struct {
	ID           uuid.UUID
	PeerID       *uuid.UUID
	IconID       *uuid.UUID
	Name         string
	Description  *string
	Type         string
	MembersCount int
	CreatedAt    time.Time
	UpdatedAt    time.Time
	DeletedAt    *time.Time
}

type MessagePreviewDB struct {
	UserID    uuid.UUID
	IsRead    bool
	ID        uuid.UUID
	StickerID *uuid.UUID
	Content   *string
	Type      string
	CreatedAt time.Time
}

type ChatListItemDB struct {
	Chat        ChatDB
	LastMessage *MessagePreviewDB
	UnreadCount int
	IsMuted     bool
	ActivityAt  time.Time
}

type ChatDetailDB struct {
	Chat            ChatDB
	Role            string
	CommentsEnabled bool
}

type MessageDB struct {
	ID               uuid.UUID
	UserID           uuid.UUID
	ChatID           uuid.UUID
	ReplyToMessageID *uuid.UUID
	StickerID        *uuid.UUID
	Content          *string
	IsEdited         bool
	IsRead           bool
	Type             string
	CreatedAt        time.Time
	UpdatedAt        time.Time
	DeletedAt        *time.Time
	IsDeleted        bool
	DeletedForMe     bool
	ViewsCount       int
	CommentsCount    int
}
