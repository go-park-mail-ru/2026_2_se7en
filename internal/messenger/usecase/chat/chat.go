package chat

import (
	"context"
	"log/slog"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/go-park-mail-ru/2026_2_se7en/internal/infrastructure/http/observability/logger"
	"github.com/go-park-mail-ru/2026_2_se7en/internal/messenger/models"
	"github.com/google/uuid"
)

type ChatUsecaseImpl struct {
	log *slog.Logger

	repo       ChatRepository
	userClient UserClient
	fileClient FileClient
}

func NewChatUsecase(repo ChatRepository, userClient UserClient, fileClient FileClient, baseLog *slog.Logger) *ChatUsecaseImpl {
	return &ChatUsecaseImpl{
		log:        logger.Scope(baseLog, logger.LayerUsecase, logger.ModuleChat),
		repo:       repo,
		userClient: userClient,
		fileClient: fileClient,
	}
}

func (uc *ChatUsecaseImpl) IsMember(ctx context.Context, userID, chatID uuid.UUID) (*models.ChatMembership, error) {
	return uc.repo.IsMember(ctx, userID, chatID)
}

func (uc *ChatUsecaseImpl) GetActiveMemberIDs(ctx context.Context, chatID uuid.UUID) ([]uuid.UUID, error) {
	return uc.repo.GetActiveMemberIDs(ctx, chatID)
}

func (uc *ChatUsecaseImpl) GetNewMessageRecipients(ctx context.Context, chatID, senderID uuid.UUID) (notify, activityOnly []uuid.UUID, err error) {
	recipients, err := uc.repo.GetChatNotificationRecipients(ctx, chatID)
	if err != nil {
		return nil, nil, err
	}
	for _, recipient := range recipients {
		if recipient.IsMuted || recipient.UserID == senderID {
			activityOnly = append(activityOnly, recipient.UserID)
		} else {
			notify = append(notify, recipient.UserID)
		}
	}
	return notify, activityOnly, nil
}

func (uc *ChatUsecaseImpl) SetChatMuted(ctx context.Context, userID, chatID uuid.UUID, muted bool) error {
	return uc.repo.SetChatMuted(ctx, userID, chatID, muted)
}

func (uc *ChatUsecaseImpl) GetListUserChats(
	ctx context.Context,
	userID uuid.UUID,
	limit int,
	chatType string,
	cursorTime *time.Time,
	cursorID uuid.UUID,
	search string,
) ([]*models.ChatListItem, error) {
	var peerMatches []uuid.UUID
	if search != "" && (chatType == "" || chatType == "dialog") {
		peerIDs, err := uc.repo.GetDialogPeerIDs(ctx, userID)
		if err != nil {
			return nil, err
		}
		for batch := range slices.Chunk(peerIDs, 100) {
			ids, err := uc.userClient.FilterIDByQuery(ctx, batch, search)
			if err != nil {
				return nil, err
			}
			peerMatches = append(peerMatches, ids...)
		}
	}

	items, err := uc.repo.GetListUserChats(ctx, userID, limit, chatType, cursorTime, cursorID, search, peerMatches)
	if err != nil {
		uc.log.ErrorContext(ctx, "GetListUserChats failed", logger.Error(err))
		return nil, err
	}
	if items == nil {
		return []*models.ChatListItem{}, nil
	}

	peerIDs := make([]uuid.UUID, 0, len(items))
	fileIDs := make([]uuid.UUID, 0, len(items))
	seenPeers := make(map[uuid.UUID]struct{}, len(items))
	seenFiles := make(map[uuid.UUID]struct{}, len(items))

	for _, item := range items {
		if item == nil || item.Chat == nil {
			continue
		}

		if item.PeerID != nil {
			id := *item.PeerID
			if _, exists := seenPeers[id]; !exists {
				seenPeers[id] = struct{}{}
				peerIDs = append(peerIDs, id)
			}
		}

		if item.Chat.Type != "dialog" && item.Chat.IconID != nil {
			id := *item.Chat.IconID
			if _, exists := seenFiles[id]; !exists {
				seenFiles[id] = struct{}{}
				fileIDs = append(fileIDs, id)
			}
		}
	}

	profiles, err := uc.userClient.GetProfiles(ctx, peerIDs)
	if err != nil {
		return nil, err
	}

	files, err := uc.fileClient.GetFiles(ctx, fileIDs)
	if err != nil {
		return nil, err
	}

	for _, item := range items {
		if item == nil || item.Chat == nil {
			continue
		}

		if item.Chat.Type == "dialog" && item.PeerID != nil {
			applyDialogProfile(item.Chat, &item.IconURL, profiles[*item.PeerID])
			continue
		}

		if item.Chat.IconID != nil {
			if file := files[*item.Chat.IconID]; file != nil {
				item.IconURL = &file.URL
			}
		}
	}

	return items, nil
}

func (uc *ChatUsecaseImpl) GetChatDetail(ctx context.Context, userID, chatID uuid.UUID) (*models.ChatDetail, error) {
	detail, err := uc.repo.GetChat(ctx, userID, chatID)
	if err != nil {
		return nil, err
	}
	if detail == nil || detail.Chat == nil {
		return detail, nil
	}

	if detail.Chat.Type == "dialog" && detail.PeerID != nil {
		profiles, err := uc.userClient.GetProfiles(
			ctx,
			[]uuid.UUID{*detail.PeerID},
		)
		if err != nil {
			return nil, err
		}
		applyDialogProfile(detail.Chat, &detail.IconURL, profiles[*detail.PeerID])
		return detail, nil
	}

	if detail.Chat.IconID != nil {
		files, err := uc.fileClient.GetFiles(
			ctx,
			[]uuid.UUID{*detail.Chat.IconID},
		)
		if err != nil {
			return nil, err
		}
		if file := files[*detail.Chat.IconID]; file != nil {
			detail.IconURL = &file.URL
		}
	}

	return detail, nil
}

func (uc *ChatUsecaseImpl) GetChatAvatarContent(ctx context.Context, userID, chatID uuid.UUID) (*models.AvatarContent, error) {
	detail, err := uc.repo.GetChat(ctx, userID, chatID)
	if err != nil {
		return nil, err
	}
	if detail == nil || detail.Chat == nil || detail.Chat.IconID == nil {
		return nil, nil
	}
	return uc.fileClient.GetAvatarContent(ctx, *detail.Chat.IconID)
}

func applyDialogProfile(chat *models.Chat, iconURL **string, profile *models.MemberProfile) {
	if chat == nil {
		return
	}
	chat.Name = dialogName(profile)
	if profile != nil {
		*iconURL = profile.AvatarURL
	}
}

func dialogName(profile *models.MemberProfile) string {
	if profile == nil {
		return "Удалённый пользователь"
	}
	parts := []string{profile.FirstName}
	if profile.LastName != nil {
		parts = append(parts, *profile.LastName)
	}
	name := strings.TrimSpace(strings.Join(parts, " "))
	if name == "" {
		return profile.Nickname
	}
	return name
}

func (uc *ChatUsecaseImpl) UpdateMessage(
	ctx context.Context,
	userID, chatID, messageID uuid.UUID,
	content string,
) (*models.Message, bool, error) {
	if strings.TrimSpace(content) == "" || utf8.RuneCountInString(content) > 4096 {
		return nil, false, models.ErrMessageContentInvalid
	}
	return uc.repo.UpdateMessage(ctx, userID, chatID, messageID, content)
}

func (uc *ChatUsecaseImpl) DeleteMessage(
	ctx context.Context,
	userID, chatID, messageID uuid.UUID,
	scope string,
) (*models.Message, bool, error) {
	if scope != models.MessageDeleteScopeMe && scope != models.MessageDeleteScopeEveryone {
		return nil, false, models.ErrInvalidChatOperation
	}
	return uc.repo.DeleteMessage(ctx, userID, chatID, messageID, scope)
}

func (uc *ChatUsecaseImpl) DeleteChat(ctx context.Context, userID, chatID uuid.UUID) error {
	current, err := uc.repo.GetChat(ctx, userID, chatID)
	if err != nil {
		return err
	}
	if err := uc.repo.DeleteChat(ctx, userID, chatID); err != nil {
		return err
	}
	if current.Chat.Type == "group" && current.Chat.IconID != nil {
		cleanupCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := uc.fileClient.DeleteFile(cleanupCtx, *current.Chat.IconID); err != nil {
			uc.log.WarnContext(ctx, "group avatar cleanup failed", logger.Error(err))
		}
	}
	return nil
}
