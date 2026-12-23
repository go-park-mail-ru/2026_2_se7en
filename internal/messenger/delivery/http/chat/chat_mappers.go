package chat

import (
	"github.com/go-park-mail-ru/2026_2_se7en/internal/messenger/avatarurl"
	"github.com/go-park-mail-ru/2026_2_se7en/internal/messenger/models"
)

func ChatItemsToResponse(items []*models.ChatListItem) ListChatsResponse {
	if items == nil {
		return ListChatsResponse{Items: []ChatItemResponse{}}
	}

	ResponseItems := make([]ChatItemResponse, 0, len(items))
	for _, item := range items {
		if item == nil || item.Chat == nil {
			continue
		}

		iconURL := item.IconURL
		if item.Chat.Type != "dialog" && iconURL != nil {
			url := avatarurl.ForChat(item.Chat.ID, item.Chat.IconID)
			iconURL = &url
		}
		Response := ChatItemResponse{
			ID:           item.Chat.ID,
			IconID:       item.Chat.IconID,
			IconURL:      iconURL,
			IsOnline:     item.IsOnline,
			Name:         item.Chat.Name,
			Description:  item.Chat.Description,
			Type:         item.Chat.Type,
			MembersCount: item.Chat.MembersCount,
			CreatedAt:    item.Chat.CreatedAt,
			UpdatedAt:    item.Chat.UpdatedAt,
			UnreadCount:  item.UnreadCount,
			IsMuted:      item.IsMuted,
		}

		if item.LastMessage != nil {
			Response.LastMessage = &MessagePreviewResponse{
				ID:        item.LastMessage.ID,
				UserID:    item.LastMessage.UserID,
				IsRead:    item.LastMessage.IsRead,
				StickerID: item.LastMessage.StickerID,
				Content:   item.LastMessage.Content,
				Type:      item.LastMessage.Type,
				CreatedAt: item.LastMessage.CreatedAt,
			}
		}

		ResponseItems = append(ResponseItems, Response)
	}

	return ListChatsResponse{Items: ResponseItems}
}

func ChatToResponse(chat *models.Chat) *ChatResponse {
	if chat == nil {
		return nil
	}

	return &ChatResponse{
		ID:           chat.ID,
		IconID:       chat.IconID,
		Name:         chat.Name,
		Description:  chat.Description,
		Type:         chat.Type,
		MembersCount: chat.MembersCount,
		CreatedAt:    chat.CreatedAt,
		UpdatedAt:    chat.UpdatedAt,
		DeletedAt:    chat.DeletedAt,
	}
}

func ChatDetailToResponse(detail *models.ChatDetail) *ChatDetailResponse {
	if detail == nil {
		return nil
	}

	chat := ChatToResponse(detail.Chat)
	if chat != nil {
		chat.IconURL = detail.IconURL
		if chat.Type != "dialog" && chat.IconURL != nil {
			url := avatarurl.ForChat(chat.ID, chat.IconID)
			chat.IconURL = &url
		}
		chat.IsOnline = detail.IsOnline
	}
	response := &ChatDetailResponse{Chat: chat, Role: detail.Role, IsMuted: detail.IsMuted}
	if chat != nil && chat.Type == "channel" {
		subscribed := detail.Role != "guest"
		response.IsSubscribed = &subscribed
		response.IsPublic = &detail.IsPublic
		response.CommentsEnabled = &detail.CommentsEnabled
		if detail.IsPublic {
			response.Link = "/api/v1/chats/" + chat.ID.String() + "/preview"
		}
	}
	return response
}
