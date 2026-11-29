package models

import (
	"time"

	"github.com/google/uuid"

	authmodel "github.com/go-park-mail-ru/2026_2_se7en/internal/auth/models"
)

const (
	MessageDeleteScopeMe       = "me"
	MessageDeleteScopeEveryone = "everyone"
)

type MessagePreview struct {
	ID        uuid.UUID
	Content   *string
	Type      string
	CreatedAt time.Time
}

type Chat struct {
	ID           uuid.UUID
	IconID       *uuid.UUID
	Name         string
	Description  *string
	Type         string
	MembersCount int
	CreatedAt    time.Time
	UpdatedAt    time.Time
	DeletedAt    *time.Time
}

type ChatListItem struct {
	Chat        *Chat
	PeerID      *uuid.UUID
	IconURL     *string
	IsOnline    *bool
	LastMessage *MessagePreview
	UnreadCount int
	ActivityAt  time.Time
}

type ChatDetail struct {
	Chat     *Chat
	PeerID   *uuid.UUID
	IconURL  *string
	IsOnline *bool
	Role     string
}

type DialogStatus uint8

const (
	DialogExisting DialogStatus = iota
	DialogCreated
	DialogRestored
)

type ChatMember struct {
	UserID  uuid.UUID
	Role    string
	Profile *authmodel.Profile
}

type ChatMembership struct {
	IsMember bool
}

type Message struct {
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
	IsDeleted        bool
	DeletedForMe     bool
}
