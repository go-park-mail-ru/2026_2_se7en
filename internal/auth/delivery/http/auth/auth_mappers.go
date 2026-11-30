package auth

import (
	"github.com/go-park-mail-ru/2026_2_se7en/internal/auth/models"
	"github.com/go-park-mail-ru/2026_2_se7en/internal/infrastructure/http/httperrors"
	"github.com/go-park-mail-ru/2026_2_se7en/internal/infrastructure/http/validation"
)

func ModelToUserResponse(user *models.User) UserResponse {
	resp := UserResponse{
		ID:          user.ID,
		Email:       user.Email,
		PhoneNumber: user.PhoneNumber,
	}

	if user.Profile != nil {
		resp.Profile = ProfileResponse{
			ID:        user.Profile.ID,
			Nickname:  user.Profile.Nickname,
			FirstName: user.Profile.FirstName,
			LastName:  user.Profile.LastName,
			Bio:       user.Profile.Bio,
			IconID:    user.Profile.IconID,
		}
	}

	return resp
}

func (r *UpdatePasswordRequest) IsValid() []httperrors.ErrorDetail {
	var details []httperrors.ErrorDetail
	if r.OldPassword == "" {
		details = append(details, httperrors.ErrorDetail{Field: "old_password", Reason: "required"})
	}
	if err := validation.ValidatePassword(r.NewPassword); err != nil {
		details = append(details, *err)
	}
	return details
}
