package chat

import (
	"github.com/go-park-mail-ru/2026_2_se7en/internal/messenger/models"
)

func ChatDBToModel(db *ChatDB) *models.Chat {
	if db == nil {
		return nil
	}

	return &models.Chat{
		ID:           db.ID,
		IconID:       db.IconID,
		Name:         db.Name,
		Description:  db.Description,
		Type:         db.Type,
		MembersCount: db.MembersCount,
		CreatedAt:    db.CreatedAt,
		UpdatedAt:    db.UpdatedAt,
		DeletedAt:    db.DeletedAt,
	}
}

func ChatListItemDBToModel(db *ChatListItemDB) *models.ChatListItem {
	if db == nil {
		return nil
	}

	item := &models.ChatListItem{
		Chat:        ChatDBToModel(&db.Chat),
		PeerID:      db.Chat.PeerID,
		UnreadCount: db.UnreadCount,
		IsMuted:     db.IsMuted,
		ActivityAt:  db.ActivityAt,
	}
	if db.LastMessage != nil {
		item.LastMessage = &models.MessagePreview{
			ID:        db.LastMessage.ID,
			UserID:    db.LastMessage.UserID,
			IsRead:    db.LastMessage.IsRead,
			StickerID: db.LastMessage.StickerID,
			Content:   db.LastMessage.Content,
			Type:      db.LastMessage.Type,
			CreatedAt: db.LastMessage.CreatedAt,
		}
	}
	return item
}

func ChatDetailDBToModel(db *ChatDetailDB) *models.ChatDetail {
	if db == nil {
		return nil
	}

	return &models.ChatDetail{
		Chat:            ChatDBToModel(&db.Chat),
		PeerID:          db.Chat.PeerID,
		Role:            db.Role,
		CommentsEnabled: db.CommentsEnabled,
	}
}

func MessageDBToModel(db *MessageDB) models.Message {
	var replyTo *models.MessageReplyPreview
	if db.ReplyToMessageID != nil {
		replyTo = &models.MessageReplyPreview{ID: *db.ReplyToMessageID}
	}

	return models.Message{
		ID:            db.ID,
		UserID:        db.UserID,
		ChatID:        db.ChatID,
		ReplyTo:       replyTo,
		StickerID:     db.StickerID,
		Content:       db.Content,
		IsEdited:      db.IsEdited,
		IsRead:        db.IsRead,
		Type:          db.Type,
		CreatedAt:     db.CreatedAt,
		UpdatedAt:     db.UpdatedAt,
		IsDeleted:     db.IsDeleted,
		DeletedForMe:  db.DeletedForMe,
		ViewsCount:    db.ViewsCount,
		CommentsCount: db.CommentsCount,
	}
}
