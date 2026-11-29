package chat

import "github.com/go-park-mail-ru/2026_2_se7en/internal/messenger/models"

func MessageToResponse(message models.Message) MessageResponse {
	content := message.Content
	stickerID := message.StickerID
	if message.IsDeleted {
		content = nil
		stickerID = nil
	}

	return MessageResponse{
		ID:               message.ID,
		UserID:           message.UserID,
		ChatID:           message.ChatID,
		ReplyToMessageID: message.ReplyToMessageID,
		StickerID:        stickerID,
		Content:          content,
		IsEdited:         message.IsEdited,
		IsRead:           message.IsRead,
		IsDeleted:        message.IsDeleted,
		DeletedForMe:     message.DeletedForMe,
		Type:             message.Type,
		CreatedAt:        message.CreatedAt,
		UpdatedAt:        message.UpdatedAt,
	}
}

func MessagesToResponse(messages []models.Message) ListMessagesResponse {
	items := make([]MessageResponse, 0, len(messages))
	for _, message := range messages {
		items = append(items, MessageToResponse(message))
	}

	return ListMessagesResponse{Items: items}
}
