package contact

import (
	"errors"
	"log/slog"
	"net/http"
	"strconv"

	"github.com/go-park-mail-ru/2026_2_se7en/internal/auth/models"
	"github.com/go-park-mail-ru/2026_2_se7en/internal/infrastructure/http/httperrors"
	httpjson "github.com/go-park-mail-ru/2026_2_se7en/internal/infrastructure/http/json"
	"github.com/go-park-mail-ru/2026_2_se7en/internal/infrastructure/http/middleware"
	"github.com/go-park-mail-ru/2026_2_se7en/internal/infrastructure/http/observability/logger"
)

type ContactDeliveryHttpImpl struct {
	log            *slog.Logger
	contactUsecase ContactUsecase
}

func NewContactDeliveryHttpImpl(contactUsecase ContactUsecase, baseLog *slog.Logger) *ContactDeliveryHttpImpl {
	return &ContactDeliveryHttpImpl{
		log:            logger.Scope(baseLog, logger.LayerDelivery, logger.ModuleContact),
		contactUsecase: contactUsecase,
	}
}

func (d *ContactDeliveryHttpImpl) HandleGetContactsList(w http.ResponseWriter, r *http.Request) {
	userID, ok := middleware.UserIDFromContext(r.Context())
	if !ok {
		httperrors.WriteError(w, httperrors.NewUnauthorized("Invalid session"))
		return
	}

	limit := 20
	offset := 0
	q := r.URL.Query().Get("q")

	if raw := r.URL.Query().Get("limit"); raw != "" {
		parsed, err := strconv.Atoi(raw)
		if err != nil || parsed < 1 || parsed > 50 {
			httperrors.WriteError(w, httperrors.NewBadRequest("Invalid limit", []httperrors.ErrorDetail{{Field: "limit", Reason: "Limit must be between 1 and 50"}}))
			return
		}
		limit = parsed
	}
	if raw := r.URL.Query().Get("offset"); raw != "" {
		if parsed, err := strconv.Atoi(raw); err == nil && parsed >= 0 {
			offset = parsed
		}
	}

	contacts, err := d.contactUsecase.GetContactsList(r.Context(), userID, limit, offset, q)
	if err != nil {
		d.log.ErrorContext(r.Context(), "HandleGetContactsList failed", logger.Error(err))
		if errors.Is(err, models.ErrOnlineStatusUnavailable) {
			httperrors.WriteError(w, httperrors.NewServiceUnavailable("Online status is unavailable", err))
			return
		}
		httperrors.WriteError(w, httperrors.NewInternalError("Something went wrong", err))
		return
	}

	httpjson.WriteJSON(w, http.StatusOK, ContactsToResponse(contacts))
}

func (d *ContactDeliveryHttpImpl) HandleCreateContact(w http.ResponseWriter, r *http.Request, req *CreateContactRequest) *httperrors.HTTPError {
	userID, ok := middleware.UserIDFromContext(r.Context())
	if !ok {
		return httperrors.NewUnauthorized("Invalid session")
	}

	err := d.contactUsecase.CreateContact(r.Context(), userID, req.Nickname, req.Pseudonym)
	if err != nil {
		d.log.ErrorContext(r.Context(), "HandleCreateContact failed", logger.Error(err))
		switch {
		case errors.Is(err, models.ErrUserNotFound):
			return httperrors.NewNotFound("User not found")
		case errors.Is(err, models.ErrContactAlreadyExists):
			return httperrors.NewConflict("User already in contacts", nil)
		case errors.Is(err, models.ErrCannotAddSelfAsContact):
			return httperrors.NewBadRequest("Cannot add self as contact", nil)
		default:
			return httperrors.NewInternalError("Something went wrong", err)
		}
	}

	w.WriteHeader(http.StatusCreated)
	return nil
}

func (d *ContactDeliveryHttpImpl) HandleDeleteContact(w http.ResponseWriter, r *http.Request, req *DeleteContactRequest) *httperrors.HTTPError {
	userID, ok := middleware.UserIDFromContext(r.Context())
	if !ok {
		return httperrors.NewUnauthorized("Invalid session")
	}

	err := d.contactUsecase.DeleteContact(r.Context(), userID, req.ContactUserID)
	if err != nil {
		d.log.ErrorContext(r.Context(), "HandleDeleteContact failed", logger.Error(err))
		if errors.Is(err, models.ErrContactNotFound) {
			return httperrors.NewNotFound("Contact not found")
		}
		return httperrors.NewInternalError("Something went wrong", err)
	}

	w.WriteHeader(http.StatusNoContent)
	return nil
}
