package profile

import (
	"errors"
	"log/slog"
	"net/http"

	"github.com/go-park-mail-ru/2026_2_se7en/internal/auth/avatarurl"
	"github.com/go-park-mail-ru/2026_2_se7en/internal/auth/models"
	usecaseprofile "github.com/go-park-mail-ru/2026_2_se7en/internal/auth/usecase/profile"
	httpavatar "github.com/go-park-mail-ru/2026_2_se7en/internal/infrastructure/http/avatar"
	"github.com/go-park-mail-ru/2026_2_se7en/internal/infrastructure/http/httperrors"
	httpjson "github.com/go-park-mail-ru/2026_2_se7en/internal/infrastructure/http/json"
	"github.com/go-park-mail-ru/2026_2_se7en/internal/infrastructure/http/middleware"
	"github.com/go-park-mail-ru/2026_2_se7en/internal/infrastructure/http/observability/logger"
	"github.com/google/uuid"
)

type ProfileDeliveryHttpImpl struct {
	log *slog.Logger
	uc  ProfileUsecase
}

func NewProfileDeliveryHttpImpl(uc ProfileUsecase, baseLog *slog.Logger) *ProfileDeliveryHttpImpl {
	return &ProfileDeliveryHttpImpl{
		log: logger.Scope(baseLog, logger.LayerDelivery, logger.ModuleProfile),
		uc:  uc,
	}
}

func (d *ProfileDeliveryHttpImpl) HandleGetProfile(w http.ResponseWriter, r *http.Request) {
	userID, ok := middleware.UserIDFromContext(r.Context())
	if !ok {
		httperrors.WriteError(w, httperrors.NewUnauthorized("Authorization required"))
		return
	}

	user, profile, err := d.uc.GetProfile(r.Context(), userID)
	if err != nil {
		d.log.ErrorContext(r.Context(), "HandleGetProfile failed", logger.Error(err))
		if errors.Is(err, models.ErrUserNotFound) || errors.Is(err, models.ErrProfileNotFound) {
			httperrors.WriteError(w, httperrors.NewNotFound("Profile not found"))
			return
		}
		httperrors.WriteError(w, httperrors.NewInternalError("Something went wrong", err))
		return
	}

	httpjson.WriteJSON(w, http.StatusOK, ToProfileResponse(user, profile))
}

func (d *ProfileDeliveryHttpImpl) HandleUpdateProfile(w http.ResponseWriter, r *http.Request, req *UpdateProfileRequest) *httperrors.HTTPError {
	userID, ok := middleware.UserIDFromContext(r.Context())
	if !ok {
		return httperrors.NewUnauthorized("Authorization required")
	}

	params := usecaseprofile.UpdateParams{
		Email:       req.Email,
		Nickname:    req.Nickname,
		FirstName:   req.FirstName,
		LastName:    req.LastName,
		Bio:         req.Bio,
		PhoneNumber: req.PhoneNumber,
	}

	if err := d.uc.UpdateProfile(r.Context(), userID, params); err != nil {
		d.log.ErrorContext(r.Context(), "HandleUpdateProfile failed", logger.Error(err))
		switch {
		case errors.Is(err, models.ErrUserNotFound),
			errors.Is(err, models.ErrProfileNotFound):
			return httperrors.NewNotFound("Profile not found")
		case errors.Is(err, models.ErrEmailTaken),
			errors.Is(err, models.ErrNicknameTaken):
			return httperrors.NewConflict(err.Error(), nil)
		default:
			return httperrors.NewInternalError("Something went wrong", err)
		}
	}

	user, profile, err := d.uc.GetProfile(r.Context(), userID)
	if err != nil {
		d.log.ErrorContext(r.Context(), "HandleUpdateProfile failed", logger.Error(err))
		if errors.Is(err, models.ErrUserNotFound) || errors.Is(err, models.ErrProfileNotFound) {
			return httperrors.NewNotFound("Profile not found")
		}
		return httperrors.NewInternalError("Something went wrong", err)
	}

	httpjson.WriteJSON(w, http.StatusOK, ToProfileResponse(user, profile))
	return nil
}

func (d *ProfileDeliveryHttpImpl) HandleUploadAvatar(w http.ResponseWriter, r *http.Request) {
	userID, ok := middleware.UserIDFromContext(r.Context())
	if !ok {
		httperrors.WriteError(w, httperrors.NewUnauthorized("Authorization required"))
		return
	}

	parsed, cleanup, err := httpavatar.Extract(w, r)
	if err != nil {
		d.log.ErrorContext(r.Context(), "HandleUploadAvatar parse failed", logger.Error(err))
		httperrors.WriteError(w, httperrors.NewBadRequest("Invalid avatar file", nil))
		return
	}
	defer cleanup()

	upload := &models.FileUpload{
		Reader:      parsed.Reader,
		Filename:    parsed.Filename,
		Size:        parsed.Size,
		ContentType: parsed.ContentType,
	}
	file, err := d.uc.UploadAvatar(r.Context(), userID, upload)
	if err != nil {
		d.log.ErrorContext(r.Context(), "HandleUploadAvatar failed", logger.Error(err))
		if errors.Is(err, models.ErrProfileNotFound) {
			httperrors.WriteError(w, httperrors.NewNotFound("Profile not found"))
			return
		}
		httperrors.WriteError(w, httperrors.NewInternalError("Failed to upload avatar", err))
		return
	}

	var avatarID *uuid.UUID
	if file != nil {
		avatarID = &file.ID
	}
	httpjson.WriteJSON(w, http.StatusOK, AvatarResponse{IconURL: avatarurl.ForUser(userID, avatarID)})
}
