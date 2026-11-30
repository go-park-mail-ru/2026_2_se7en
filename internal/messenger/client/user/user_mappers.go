package user

import (
	"errors"

	"github.com/go-park-mail-ru/2026_2_se7en/internal/messenger/models"
	authv1 "github.com/go-park-mail-ru/2026_2_se7en/proto/auth/v1"
	"github.com/google/uuid"
)

func UserProfileToModel(source *authv1.UserProfile) (*models.MemberProfile, error) {
	if source == nil {
		return nil, errors.New("user profile is nil")
	}

	userID, err := uuid.Parse(source.GetUserId())
	if err != nil {
		return nil, err
	}

	profileID, err := uuid.Parse(source.GetProfileId())
	if err != nil {
		return nil, err
	}

	profile := &models.MemberProfile{
		ID:        profileID,
		UserID:    userID,
		Nickname:  source.GetNickname(),
		FirstName: source.GetFirstName(),
		LastName:  source.LastName,
		Bio:       source.Bio,
		AvatarURL: source.AvatarUrl,
	}
	if source.AvatarFileId != nil {
		fileID, err := uuid.Parse(source.GetAvatarFileId())
		if err != nil {
			return nil, err
		}
		profile.IconID = &fileID
	}
	if source.GetCreatedAt() != nil {
		profile.CreatedAt = source.GetCreatedAt().AsTime()
	}
	if source.GetUpdatedAt() != nil {
		profile.UpdatedAt = source.GetUpdatedAt().AsTime()
	}

	return profile, nil
}
