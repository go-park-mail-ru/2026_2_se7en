package chat

import (
	"context"
	"time"

	"github.com/go-park-mail-ru/2026_2_se7en/internal/messenger/models"
	"github.com/google/uuid"
)

type ChatUsecase interface {
	IsMember(ctx context.Context, userID, chatID uuid.UUID) (*models.ChatMembership, error)
	GetActiveMemberIDs(ctx context.Context, chatID uuid.UUID) ([]uuid.UUID, error)
	GetNewMessageRecipients(ctx context.Context, chatID, senderID uuid.UUID) (notify, activityOnly []uuid.UUID, err error)
	SetChatMuted(ctx context.Context, userID, chatID uuid.UUID, muted bool) error
	GetListUserChats(ctx context.Context, userID uuid.UUID, limit int, chatType string, cursorTime *time.Time, cursorID uuid.UUID, search string) ([]*models.ChatListItem, error)
	GetChatDetail(ctx context.Context, userID, chatID uuid.UUID) (*models.ChatDetail, error)
	GetChatAvatarContent(ctx context.Context, userID, chatID uuid.UUID) (*models.AvatarContent, error)
	DeleteChat(ctx context.Context, userID, chatID uuid.UUID) error

	CreateDialog(ctx context.Context, userID, peerID uuid.UUID) (*models.ChatDetail, models.DialogStatus, error)
	HideDialog(ctx context.Context, userID, chatID uuid.UUID) error

	CreateChannel(ctx context.Context, userID uuid.UUID, name string, description *string, public, commentsEnabled bool) (*models.ChatDetail, error)
	PreviewChannel(ctx context.Context, userID, chatID uuid.UUID) (*models.ChatDetail, error)
	SubscribeChannel(ctx context.Context, userID, chatID uuid.UUID) (*models.ChatDetail, error)
	AdvanceChannelRead(ctx context.Context, userID, chatID, messageID uuid.UUID) (bool, error)
	RecordMessageViews(ctx context.Context, userID, chatID uuid.UUID, messageIDs []uuid.UUID) ([]models.MessageViewsCount, error)
	CreateGroup(ctx context.Context, userID uuid.UUID, name string, description *string, members []uuid.UUID) (*models.ChatDetail, error)
	UpdateGroup(ctx context.Context, userID, chatID uuid.UUID, name, description *string, setDescription bool, public, commentsEnabled *bool) (*models.ChatDetail, error)
	UploadGroupAvatar(ctx context.Context, userID, chatID uuid.UUID, upload *models.FileUpload) (*models.ChatDetail, error)
	GetListMembers(ctx context.Context, userID, chatID uuid.UUID) ([]models.ChatMember, error)
	AddMember(ctx context.Context, userID, chatID, newUserID uuid.UUID) (*models.ChatMember, error)
	UpdateMemberRole(ctx context.Context, userID, chatID, targetID uuid.UUID, role string) (*models.ChatMember, error)
	ChangeGroupCreator(ctx context.Context, userID, chatID, targetID uuid.UUID, leave bool) error
	RemoveMember(ctx context.Context, userID, chatID, targetID uuid.UUID) error

	GetNotificationPreview(ctx context.Context, userID, chatID, messageID uuid.UUID) (*models.NotificationPreview, error)
	SearchMessages(ctx context.Context, userID uuid.UUID, chatID, before *uuid.UUID, limit int, query string) ([]models.Message, error)
	GetInitialMessageWindow(ctx context.Context, userID, chatID uuid.UUID, limit int) (models.InitialMessageWindow, error)
	GetForwardMessages(ctx context.Context, userID, chatID uuid.UUID, limit int, after *uuid.UUID) ([]models.Message, error)
	GetListMessages(ctx context.Context, userID, chatID uuid.UUID, limit int, before *uuid.UUID) ([]models.Message, error)
	GetMessageComments(ctx context.Context, userID, chatID, postID uuid.UUID, limit int, before *uuid.UUID) ([]models.Message, error)
	CreateMessage(ctx context.Context, userID, chatID uuid.UUID, replyToMessageID, stickerID *uuid.UUID, content *string, messageType string) (*models.Message, error)
	UpdateMessage(ctx context.Context, userID, chatID, messageID uuid.UUID, content string) (*models.Message, bool, error)
	DeleteMessage(ctx context.Context, userID, chatID, messageID uuid.UUID, scope string) (*models.Message, bool, error)
	MarkMessageRead(ctx context.Context, userID, chatID, messageID uuid.UUID) (bool, error)
}
