package auth

import (
	"errors"
	"net/http"

	"github.com/go-park-mail-ru/2026_2_se7en/internal/auth/models"
	"github.com/go-park-mail-ru/2026_2_se7en/internal/infrastructure/http/httperrors"
	"github.com/go-park-mail-ru/2026_2_se7en/internal/infrastructure/http/middleware"
	"github.com/go-park-mail-ru/2026_2_se7en/internal/infrastructure/http/observability/logger"
)

func (d *AuthDeliveryHttpImpl) HandleUpdatePassword(w http.ResponseWriter, r *http.Request, req *UpdatePasswordRequest) *httperrors.HTTPError {
	userID, ok := middleware.UserIDFromContext(r.Context())
	if !ok {
		return httperrors.NewUnauthorized("Authorization required")
	}

	if err := d.authUsecase.UpdatePassword(r.Context(), userID, req.OldPassword, req.NewPassword); err != nil {
		d.log.ErrorContext(r.Context(), "HandleUpdatePassword failed", logger.Error(err))
		if errors.Is(err, models.ErrInvalidCredentials) {
			return httperrors.NewBadRequest("Invalid old password", []httperrors.ErrorDetail{
				{Field: "old_password", Reason: "invalid_old_password"},
			})
		}
		return httperrors.NewInternalError("Something went wrong", err)
	}

	w.WriteHeader(http.StatusNoContent)
	return nil
}
