package users

import (
	"github.com/go-park-mail-ru/2026_2_se7en/internal/auth/models"
	profileRepo "github.com/go-park-mail-ru/2026_2_se7en/internal/auth/repository/profile"
)

func UserSearchDBToModel(db *UserSearchDB) models.UserSearchResult {
	profile := profileRepo.ProfileDBToModel(&db.Profile)
	profile.AvatarURL = db.AvatarURL
	return models.UserSearchResult{Profile: *profile, IsContact: db.IsContact}
}
