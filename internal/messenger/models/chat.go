package models

import (
	"time"

	"github.com/google/uuid"
)

type ChatType string

const (
	ChatTypeDialog  ChatType = "dialog"
	ChatTypeGroup   ChatType = "group"
	ChatTypeChannel ChatType = "channel"
)

type ChatRole string

const (
	ChatRoleCreator ChatRole = "creator"
	ChatRoleAdmin   ChatRole = "admin"
	ChatRoleMember  ChatRole = "member"
)

const (
	MessageDeleteScopeMe       = "me"
	MessageDeleteScopeEveryone = "everyone"
)

type NotificationPreview struct {
	Title     string
	Body      string
	AvatarURL *string
}

type NotificationMessage struct {
	AuthorID      uuid.UUID
	ChannelName   *string
	ChannelIconID *uuid.UUID
	Type          string
	Content       *string
}

type InitialMessageWindow struct {
	Items         []Message
	FirstUnreadID *uuid.UUID
	HasMoreOlder  bool
	HasMoreNewer  bool
}

type MessagePreview struct {
	UserID    uuid.UUID
	IsRead    bool
	ID        uuid.UUID
	StickerID *uuid.UUID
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
	IsMuted     bool
	ActivityAt  time.Time
}

type ChatDetail struct {
	IsPublic        bool
	CommentsEnabled bool
	IsMuted         bool
	Chat            *Chat
	PeerID          *uuid.UUID
	IconURL         *string
	IsOnline        *bool
	Role            string
}

type DialogStatus uint8

const (
	DialogExisting DialogStatus = iota
	DialogCreated
	DialogRestored
)

type MemberProfile struct {
	ID        uuid.UUID
	UserID    uuid.UUID
	IconID    *uuid.UUID
	Nickname  string
	FirstName string
	LastName  *string
	Bio       *string
	AvatarURL *string
	CreatedAt time.Time
	UpdatedAt time.Time
}

type ChatMember struct {
	UserID   uuid.UUID
	Role     string
	Profile  *MemberProfile
	ChatType ChatType
}

type ChatMembership struct {
	IsMember bool
}

type ChatNotificationRecipient struct {
	UserID  uuid.UUID
	IsMuted bool
}

type Message struct {
	Attachments   []Attachment
	ChatName      string
	ChatPeerID    *uuid.UUID
	ID            uuid.UUID
	UserID        uuid.UUID
	ChatID        uuid.UUID
	ReplyTo       *MessageReplyPreview
	StickerID     *uuid.UUID
	Content       *string
	IsEdited      bool
	IsRead        bool
	Type          string
	CreatedAt     time.Time
	UpdatedAt     time.Time
	IsDeleted     bool
	DeletedForMe  bool
	ViewsCount    int
	CommentsCount int
}

type MessageViewsCount struct {
	MessageID  uuid.UUID
	ViewsCount int
	Changed    bool
}

type MessageReplyPreview struct {
	ID        uuid.UUID
	UserID    uuid.UUID
	Nickname  string
	StickerID *uuid.UUID
	Content   *string
	IsDeleted bool
}
