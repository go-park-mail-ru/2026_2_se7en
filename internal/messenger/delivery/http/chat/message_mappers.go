package chat

import (
	"github.com/go-park-mail-ru/2026_2_se7en/internal/messenger/models"
	"github.com/google/uuid"
)

func MessageToResponse(message models.Message) MessageResponse {
	content := message.Content
	stickerID := message.StickerID
	attachments := message.Attachments
	if message.IsDeleted {
		content = nil
		stickerID = nil
		attachments = nil
	}
	var replyTo *MessageReplyResponse
	if message.ReplyTo != nil {
		replyTo = &MessageReplyResponse{ID: message.ReplyTo.ID, StickerID: message.ReplyTo.StickerID}
		if message.ReplyTo.UserID != uuid.Nil {
			replyContent := message.ReplyTo.Content
			if message.ReplyTo.IsDeleted {
				replyContent = nil
			}
			userID := message.ReplyTo.UserID
			isDeleted := message.ReplyTo.IsDeleted
			replyTo.UserID = &userID
			replyTo.Nickname = message.ReplyTo.Nickname
			replyTo.Content = replyContent
			replyTo.IsDeleted = &isDeleted
		}
	}

	return MessageResponse{
		Attachments:   attachments,
		ID:            message.ID,
		UserID:        message.UserID,
		ChatID:        message.ChatID,
		ChatName:      message.ChatName,
		ReplyTo:       replyTo,
		StickerID:     stickerID,
		Content:       content,
		IsEdited:      message.IsEdited,
		IsRead:        message.IsRead,
		IsDeleted:     message.IsDeleted,
		DeletedForMe:  message.DeletedForMe,
		ViewsCount:    message.ViewsCount,
		CommentsCount: message.CommentsCount,
		Type:          message.Type,
		CreatedAt:     message.CreatedAt,
		UpdatedAt:     message.UpdatedAt,
	}
}

func MessagesToResponse(messages []models.Message) ListMessagesResponse {
	items := make([]MessageResponse, 0, len(messages))
	for _, message := range messages {
		items = append(items, MessageToResponse(message))
	}

	return ListMessagesResponse{Items: items}
}
