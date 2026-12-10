package users

import (
	"github.com/go-park-mail-ru/2026_2_se7en/internal/auth/avatarurl"
	"github.com/go-park-mail-ru/2026_2_se7en/internal/auth/models"
)

func UserProfilesToResponse(profiles []models.UserSearchResult) []UserSearchResponse {
	result := make([]UserSearchResponse, 0, len(profiles))
	for _, item := range profiles {
		profile := item.Profile
		var iconURL *string
		if profile.AvatarURL != nil {
			url := avatarurl.ForUser(profile.UserID, profile.IconID)
			iconURL = &url
		}
		result = append(result, UserSearchResponse{
			UserID: profile.UserID, Nickname: profile.Nickname, FirstName: profile.FirstName,
			LastName: profile.LastName, IconID: profile.IconID, IconURL: iconURL,
			IsOnline: item.IsOnline, IsContact: item.IsContact,
		})
	}
	return result
}
