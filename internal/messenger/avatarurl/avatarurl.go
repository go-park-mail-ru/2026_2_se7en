package avatarurl

import "github.com/google/uuid"

func ForChat(chatID uuid.UUID, avatarID *uuid.UUID) string {
	url := "/api/v1/chats/" + chatID.String() + "/avatar"
	if avatarID != nil {
		url += "?v=" + avatarID.String()
	}
	return url
}
