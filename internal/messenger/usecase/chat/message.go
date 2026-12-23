package chat

import (
	"context"
	"errors"
	"strings"

	"github.com/go-park-mail-ru/2026_2_se7en/internal/infrastructure/http/observability/logger"
	"github.com/go-park-mail-ru/2026_2_se7en/internal/messenger/avatarurl"
	"github.com/go-park-mail-ru/2026_2_se7en/internal/messenger/models"
	"github.com/google/uuid"
)

const notificationPreviewLength = 140

func notificationBody(m *models.NotificationMessage) string {
	if m.Content != nil {
		text := strings.Join(strings.Fields(*m.Content), " ")
		chars := []rune(text)
		if len(chars) > notificationPreviewLength {
			return string(chars[:notificationPreviewLength-1]) + "…"
		}
		if text != "" {
			return text
		}
	}
	switch m.Type {
	case "attachment":
		return "Вложение"
	case "sticker":
		return "Стикер"
	default:
		return "Новое сообщение"
	}
}

func (uc *ChatUsecaseImpl) GetNotificationPreview(ctx context.Context, userID, chatID, messageID uuid.UUID) (*models.NotificationPreview, error) {
	m, err := uc.repo.GetNotificationMessage(ctx, userID, chatID, messageID)
	if err != nil {
		return nil, err
	}
	preview := &models.NotificationPreview{Body: notificationBody(m)}
	if m.ChannelName != nil {
		preview.Title = *m.ChannelName
		if m.ChannelIconID != nil {
			url := avatarurl.ForChat(chatID, m.ChannelIconID)
			preview.AvatarURL = &url
		}
		return preview, nil
	}
	profiles, err := uc.userClient.GetProfiles(ctx, []uuid.UUID{m.AuthorID})
	if err != nil {
		return nil, err
	}
	p := profiles[m.AuthorID]
	preview.Title = dialogName(p)
	if p != nil {
		preview.AvatarURL = p.AvatarURL
	}
	return preview, nil
}

func (uc *ChatUsecaseImpl) GetListMessages(ctx context.Context, userID, chatID uuid.UUID, limit int, before *uuid.UUID) ([]models.Message, error) {
	if err := uc.checkMessagePage(ctx, userID, chatID, before); err != nil {
		return nil, err
	}
	messages, err := uc.repo.GetListMessages(ctx, userID, chatID, limit, before)
	return uc.prepareMessagePage(ctx, messages, err)
}

func (uc *ChatUsecaseImpl) GetMessageComments(ctx context.Context, userID, chatID, postID uuid.UUID, limit int, before *uuid.UUID) ([]models.Message, error) {
	detail, err := uc.repo.GetChat(ctx, userID, chatID)
	if err != nil {
		return nil, err
	}
	if detail.Chat == nil || detail.Chat.Type != string(models.ChatTypeChannel) {
		return nil, models.ErrInvalidChatOperation
	}
	if before != nil {
		exists, existsErr := uc.repo.MessageExists(ctx, chatID, *before)
		if existsErr != nil {
			return nil, existsErr
		}
		if !exists {
			return nil, models.ErrMessageNotFound
		}
	}
	messages, err := uc.repo.GetMessageComments(ctx, userID, chatID, postID, limit, before)
	return uc.prepareMessagePage(ctx, messages, err)
}

func (uc *ChatUsecaseImpl) GetInitialMessageWindow(ctx context.Context, userID, chatID uuid.UUID, limit int) (models.InitialMessageWindow, error) {
	window, err := uc.repo.GetInitialMessageWindow(ctx, userID, chatID, limit)
	if err != nil {
		return models.InitialMessageWindow{}, err
	}
	if err = uc.enrichReplyPreviews(ctx, window.Items); err != nil {
		return models.InitialMessageWindow{}, err
	}
	return window, nil
}

func (uc *ChatUsecaseImpl) GetForwardMessages(ctx context.Context, userID, chatID uuid.UUID, limit int, after *uuid.UUID) ([]models.Message, error) {
	if err := uc.checkMessagePage(ctx, userID, chatID, after); err != nil {
		return nil, err
	}
	messages, err := uc.repo.GetForwardMessages(ctx, userID, chatID, limit, after)
	return uc.prepareMessagePage(ctx, messages, err)
}

func (uc *ChatUsecaseImpl) SearchMessages(ctx context.Context, userID uuid.UUID, chatID, before *uuid.UUID, limit int, query string) ([]models.Message, error) {
	if chatID != nil {
		if err := uc.checkMessagePage(ctx, userID, *chatID, before); err != nil {
			return nil, err
		}
	}
	messages, err := uc.repo.SearchMessages(ctx, userID, chatID, before, limit, query)
	messages, err = uc.prepareMessagePage(ctx, messages, err)
	if err != nil || chatID != nil {
		return messages, err
	}

	peerIDs := make([]uuid.UUID, 0, len(messages))
	seen := make(map[uuid.UUID]struct{}, len(messages))
	for _, message := range messages {
		if message.ChatPeerID != nil {
			id := *message.ChatPeerID
			if _, exists := seen[id]; !exists {
				peerIDs = append(peerIDs, id)
				seen[id] = struct{}{}
			}
		}
	}
	if len(peerIDs) == 0 {
		return messages, nil
	}

	profiles, err := uc.userClient.GetProfiles(ctx, peerIDs)
	if err != nil {
		return nil, err
	}
	for i := range messages {
		if id := messages[i].ChatPeerID; id != nil {
			messages[i].ChatName = dialogName(profiles[*id])
		}
	}
	return messages, nil
}

func (uc *ChatUsecaseImpl) checkMessagePage(ctx context.Context, userID, chatID uuid.UUID, cursor *uuid.UUID) error {
	if _, err := uc.repo.GetChat(ctx, userID, chatID); err != nil {
		if !errors.Is(err, models.ErrChatNotFound) {
			return err
		}
		if _, previewErr := uc.repo.PreviewChannel(ctx, userID, chatID); previewErr != nil {
			return err
		}
	}
	if cursor == nil {
		return nil
	}
	exists, err := uc.repo.MessageExists(ctx, chatID, *cursor)
	if err != nil {
		return err
	}
	if !exists {
		return models.ErrMessageNotFound
	}
	return nil
}

func (uc *ChatUsecaseImpl) prepareMessagePage(ctx context.Context, messages []models.Message, err error) ([]models.Message, error) {
	if err != nil {
		return nil, err
	}
	if err := uc.enrichReplyPreviews(ctx, messages); err != nil {
		uc.log.ErrorContext(ctx, "GetListMessages profile lookup failed", logger.Error(err))
		return nil, err
	}
	return messages, nil
}

func (uc *ChatUsecaseImpl) CreateMessage(ctx context.Context, userID, chatID uuid.UUID, replyToMessageID, stickerID *uuid.UUID, content *string, messageType string) (*models.Message, error) {
	message, err := uc.repo.CreateMessage(ctx, userID, chatID, replyToMessageID, stickerID, content, messageType)
	if err != nil || message == nil {
		return message, err
	}
	if err := uc.enrichReplyPreviews(ctx, []models.Message{*message}); err != nil {
		uc.log.ErrorContext(ctx, "CreateMessage profile lookup failed", logger.Error(err))
		return nil, err
	}
	return message, nil
}

func (uc *ChatUsecaseImpl) enrichReplyPreviews(ctx context.Context, messages []models.Message) error {
	ids := make([]uuid.UUID, 0, len(messages))
	seen := make(map[uuid.UUID]struct{}, len(messages))
	for i := range messages {
		if messages[i].ReplyTo == nil || messages[i].ReplyTo.UserID == uuid.Nil {
			continue
		}
		id := messages[i].ReplyTo.UserID
		if _, exists := seen[id]; exists {
			continue
		}
		seen[id] = struct{}{}
		ids = append(ids, id)
	}
	if len(ids) == 0 {
		return nil
	}

	profiles, err := uc.userClient.GetProfiles(ctx, ids)
	if err != nil {
		return err
	}
	for i := range messages {
		if messages[i].ReplyTo == nil || messages[i].ReplyTo.UserID == uuid.Nil {
			continue
		}
		nickname := "Пользователь"
		if profile := profiles[messages[i].ReplyTo.UserID]; profile != nil && strings.TrimSpace(profile.Nickname) != "" {
			nickname = profile.Nickname
		}
		messages[i].ReplyTo.Nickname = nickname
	}
	return nil
}

func (uc *ChatUsecaseImpl) MarkMessageRead(ctx context.Context, userID, chatID, messageID uuid.UUID) (bool, error) {
	changed, err := uc.repo.MarkMessageRead(ctx, userID, chatID, messageID)
	if err != nil || changed {
		if err != nil {
			uc.log.ErrorContext(ctx, "MarkMessageRead failed", logger.Error(err))
		}

		return changed, err
	}

	if _, err := uc.repo.GetChat(ctx, userID, chatID); err != nil {
		uc.log.ErrorContext(ctx, "MarkMessageRead failed", logger.Error(err))

		return false, err
	}

	authorID, err := uc.repo.GetMessageAuthor(ctx, chatID, messageID)
	if err != nil {
		uc.log.ErrorContext(ctx, "MarkMessageRead failed", logger.Error(err))

		return false, err
	}

	if authorID == userID {
		return false, models.ErrInvalidChatOperation
	}

	return false, nil
}
