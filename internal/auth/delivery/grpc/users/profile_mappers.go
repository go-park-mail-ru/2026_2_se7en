package users

import (
	"github.com/go-park-mail-ru/2026_2_se7en/internal/auth/avatarurl"
	"github.com/go-park-mail-ru/2026_2_se7en/internal/auth/models"
	authv1 "github.com/go-park-mail-ru/2026_2_se7en/proto/auth/v1"
	"google.golang.org/protobuf/types/known/timestamppb"
)

func ModelToUserProfile(profile *models.Profile) *authv1.UserProfile {
	var avatarURL *string
	if profile.AvatarURL != nil {
		url := avatarurl.ForUser(profile.UserID, profile.IconID)
		avatarURL = &url
	}
	result := &authv1.UserProfile{
		UserId:    profile.UserID.String(),
		ProfileId: profile.ID.String(),
		Nickname:  profile.Nickname,
		FirstName: profile.FirstName,
		LastName:  profile.LastName,
		Bio:       profile.Bio,
		AvatarUrl: avatarURL,
		CreatedAt: timestamppb.New(profile.CreatedAt),
		UpdatedAt: timestamppb.New(profile.UpdatedAt),
	}
	if profile.IconID != nil {
		id := profile.IconID.String()
		result.AvatarFileId = &id
	}
	return result
}
