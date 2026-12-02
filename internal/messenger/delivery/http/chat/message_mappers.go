package chat

import (
	"github.com/go-park-mail-ru/2026_2_se7en/internal/messenger/models"
	"github.com/google/uuid"
)

func MessageToResponse(message models.Message) MessageResponse {
	content := message.Content
	stickerID := message.StickerID
	if message.IsDeleted {
		content = nil
		stickerID = nil
	}
	var replyTo *MessageReplyResponse
	if message.ReplyTo != nil && message.ReplyTo.UserID != uuid.Nil {
		replyContent := message.ReplyTo.Content
		if message.ReplyTo.IsDeleted {
			replyContent = nil
		}
		userID := message.ReplyTo.UserID
		isDeleted := message.ReplyTo.IsDeleted
		replyTo = &MessageReplyResponse{
			ID:        message.ReplyTo.ID,
			UserID:    &userID,
			Nickname:  message.ReplyTo.Nickname,
			Content:   replyContent,
			IsDeleted: &isDeleted,
		}
	}

	return MessageResponse{
		ID:           message.ID,
		UserID:       message.UserID,
		ChatID:       message.ChatID,
		ChatName:     message.ChatName,
		ReplyTo:      replyTo,
		StickerID:    stickerID,
		Content:      content,
		IsEdited:     message.IsEdited,
		IsRead:       message.IsRead,
		IsDeleted:    message.IsDeleted,
		DeletedForMe: message.DeletedForMe,
		ViewsCount:   message.ViewsCount,
		Type:         message.Type,
		CreatedAt:    message.CreatedAt,
		UpdatedAt:    message.UpdatedAt,
	}
}

func MessagesToResponse(messages []models.Message) ListMessagesResponse {
	items := make([]MessageResponse, 0, len(messages))
	for _, message := range messages {
		items = append(items, MessageToResponse(message))
	}

	return ListMessagesResponse{Items: items}
}
