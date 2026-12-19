package register

import (
	"github.com/go-park-mail-ru/2026_2_se7en/internal/infrastructure/http/httperrors"
	"github.com/google/uuid"
	"strings"

	"github.com/go-park-mail-ru/2026_2_se7en/internal/infrastructure/http/validation"
)

func (r *RegisterRequest) IsValid() []httperrors.ErrorDetail {
	var details []httperrors.ErrorDetail

	if r.PhoneNumber != nil {
		p := strings.TrimSpace(*r.PhoneNumber)
		if p == "" {
			r.PhoneNumber = nil
		} else {
			r.PhoneNumber = &p
		}
	}

	r.FirstName = strings.TrimSpace(r.FirstName)
	if r.LastName != nil {
		l := strings.TrimSpace(*r.LastName)
		if l == "" {
			r.LastName = nil
		} else {
			r.LastName = &l
		}
	}

	if err := validation.ValidateEmail(r.Email); err != nil {
		details = append(details, *err)
	}

	if err := validation.ValidatePassword(r.Password); err != nil {
		details = append(details, *err)
	}

	if err := validation.ValidatePhoneNumber(r.PhoneNumber); err != nil {
		details = append(details, *err)
	}

	if err := validation.ValidateNickname(r.Nickname); err != nil {
		details = append(details, *err)
	}

	if err := validation.ValidateFirstName(r.FirstName); err != nil {
		details = append(details, *err)
	}

	if err := validation.ValidateLastName(r.LastName); err != nil {
		details = append(details, *err)
	}

	return details
}

func (r *ChallengeRequest) IsValid() []httperrors.ErrorDetail {
	if r.RegistrationID == uuid.Nil {
		return []httperrors.ErrorDetail{{Field: "registration_id", Reason: "required"}}
	}
	return nil
}
func (r *VerifyRequest) IsValid() []httperrors.ErrorDetail {
	details := (&ChallengeRequest{RegistrationID: r.RegistrationID}).IsValid()
	if len(r.Code) != 6 || strings.IndexFunc(r.Code, func(c rune) bool { return c < '0' || c > '9' }) != -1 {
		details = append(details, httperrors.ErrorDetail{Field: "code", Reason: "must contain six digits"})
	}
	return details
}
