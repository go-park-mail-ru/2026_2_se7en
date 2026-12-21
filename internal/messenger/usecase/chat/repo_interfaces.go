package chat

import (
	"context"
	"time"

	"github.com/go-park-mail-ru/2026_2_se7en/internal/messenger/models"

	"github.com/google/uuid"
)

type ChatRepository interface {
	IsMember(ctx context.Context, userID, chatID uuid.UUID) (*models.ChatMembership, error)
	GetActiveMemberIDs(ctx context.Context, chatID uuid.UUID) ([]uuid.UUID, error)
	GetChatNotificationRecipients(ctx context.Context, chatID uuid.UUID) ([]models.ChatNotificationRecipient, error)
	SetChatMuted(ctx context.Context, userID, chatID uuid.UUID, muted bool) error
	GetListUserChats(ctx context.Context, userID uuid.UUID, limit int, chatType string, cursorTime *time.Time, cursorID uuid.UUID, search string, peerMatches []uuid.UUID) ([]*models.ChatListItem, error)
	GetDialogPeerIDs(ctx context.Context, userID uuid.UUID) ([]uuid.UUID, error)
	GetChat(ctx context.Context, userID, chatID uuid.UUID) (*models.ChatDetail, error)
	DeleteChat(ctx context.Context, userID, chatID uuid.UUID) error

	CreateChat(ctx context.Context, userID, peerID uuid.UUID) (uuid.UUID, models.DialogStatus, error)
	HideDialog(ctx context.Context, userID, chatID uuid.UUID) error

	CreateChannel(ctx context.Context, userID uuid.UUID, name string, description *string, public, commentsEnabled bool) (*models.ChatDetail, error)
	PreviewChannel(ctx context.Context, userID, chatID uuid.UUID) (*models.ChatDetail, error)
	SubscribeChannel(ctx context.Context, userID, chatID uuid.UUID) (*models.ChatDetail, error)
	AdvanceChannelRead(ctx context.Context, userID, chatID, messageID uuid.UUID) (bool, error)
	RecordMessageViews(ctx context.Context, userID, chatID uuid.UUID, messageIDs []uuid.UUID) ([]models.MessageViewsCount, error)
	CreateGroup(ctx context.Context, userID uuid.UUID, name string, description *string, members []uuid.UUID) (*models.ChatDetail, error)
	UpdateGroup(ctx context.Context, userID, chatID uuid.UUID, name, description *string, setDescription bool, public, commentsEnabled *bool) (*models.ChatDetail, error)
	UpdateGroupAvatar(ctx context.Context, userID, chatID, fileID uuid.UUID) (*models.ChatDetail, *uuid.UUID, error)
	GetListMembers(ctx context.Context, userID, chatID uuid.UUID) ([]models.ChatMember, error)
	AddMember(ctx context.Context, userID, chatID, newUserID uuid.UUID) (*models.ChatMember, error)
	UpdateMemberRole(ctx context.Context, userID, chatID, targetID uuid.UUID, role string) (*models.ChatMember, error)
	ChangeGroupCreator(ctx context.Context, userID, chatID, targetID uuid.UUID, leave bool) error
	RemoveMember(ctx context.Context, userID, chatID, targetID uuid.UUID) error

	MessageExists(ctx context.Context, chatID, messageID uuid.UUID) (bool, error)
	GetNotificationMessage(ctx context.Context, userID, chatID, messageID uuid.UUID) (*models.NotificationMessage, error)
	SearchMessages(ctx context.Context, userID uuid.UUID, chatID, before *uuid.UUID, limit int, query string) ([]models.Message, error)
	GetInitialMessageWindow(ctx context.Context, userID, chatID uuid.UUID, limit int) (models.InitialMessageWindow, error)
	GetForwardMessages(ctx context.Context, userID, chatID uuid.UUID, limit int, after *uuid.UUID) ([]models.Message, error)
	GetListMessages(ctx context.Context, userID, chatID uuid.UUID, limit int, before *uuid.UUID) ([]models.Message, error)
	GetMessageComments(ctx context.Context, userID, chatID, postID uuid.UUID, limit int, before *uuid.UUID) ([]models.Message, error)
	CreateMessage(ctx context.Context, userID, chatID uuid.UUID, replyToMessageID, stickerID *uuid.UUID, content *string, messageType string) (*models.Message, error)
	UpdateMessage(ctx context.Context, userID, chatID, messageID uuid.UUID, content string) (*models.Message, bool, error)
	DeleteMessage(ctx context.Context, userID, chatID, messageID uuid.UUID, scope string) (*models.Message, bool, error)
	MarkMessageRead(ctx context.Context, userID, chatID, messageID uuid.UUID) (bool, error)
	GetMessageAuthor(ctx context.Context, chatID, messageID uuid.UUID) (uuid.UUID, error)
}
