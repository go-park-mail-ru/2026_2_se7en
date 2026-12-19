package avatarurl

import "github.com/google/uuid"

func ForUser(userID uuid.UUID, avatarID *uuid.UUID) string {
	url := "/api/v1/users/" + userID.String() + "/avatar"
	if avatarID != nil {
		url += "?v=" + avatarID.String()
	}
	return url
}
