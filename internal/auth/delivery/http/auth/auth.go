package auth

import (
	"errors"
	"log/slog"
	"net/http"

	"github.com/go-park-mail-ru/2026_2_se7en/internal/infrastructure/http/cookie"
	"github.com/go-park-mail-ru/2026_2_se7en/internal/infrastructure/http/httperrors"
	httpjson "github.com/go-park-mail-ru/2026_2_se7en/internal/infrastructure/http/json"
	"github.com/go-park-mail-ru/2026_2_se7en/internal/infrastructure/http/middleware"
	"github.com/go-park-mail-ru/2026_2_se7en/internal/infrastructure/http/observability/logger"
	"github.com/google/uuid"

	"github.com/go-park-mail-ru/2026_2_se7en/internal/auth/models"
)

type SessionDisconnecter interface {
	DisconnectSession(sessionID uuid.UUID)
}

type AuthDeliveryHttpImpl struct {
	log *slog.Logger

	authUsecase         AuthUsecase
	sessionDisconnecter SessionDisconnecter
}

func NewAuthDeliveryHttpImpl(authUsecase AuthUsecase, disconnecter SessionDisconnecter, baseLog *slog.Logger) *AuthDeliveryHttpImpl {
	return &AuthDeliveryHttpImpl{
		log: logger.Scope(baseLog, logger.LayerDelivery, logger.ModuleAuth),

		authUsecase:         authUsecase,
		sessionDisconnecter: disconnecter,
	}
}

// HandleLogin godoc
// @Summary      Вход в систему
// @Description  Аутентификация пользователя по email и паролю
// @Tags         auth
// @Accept       json
// @Produce      json
// @Param        request body LoginRequest true "Данные для входа"
// @Success      200  {object} UserResponse
// @Failure 400 {object} httperrors.ErrorResponse
// @Failure 401 {object} httperrors.ErrorResponse
// @Failure 409 {object} httperrors.ErrorResponse
// @Failure 500 {object} httperrors.ErrorResponse
// @Router       /auth/login [post]
func (d *AuthDeliveryHttpImpl) HandleLogin(w http.ResponseWriter, r *http.Request, req *LoginRequest) *httperrors.HTTPError {

	result, err := d.authUsecase.Login(r.Context(), req.Email, req.Password)
	if err != nil {
		d.log.ErrorContext(r.Context(), "HandleLogin failed", logger.Error(err))

		if errors.Is(err, models.ErrInvalidCredentials) || errors.Is(err, models.ErrUserNotFound) {
			return httperrors.NewUnauthorized("Incorrect email or password")
		}
		return httperrors.NewInternalError("Something went wrong", err)
	}

	cookie.SetSessionCookie(w, r, result.SessionID.String(), models.SessionTTL)

	response := ModelToUserResponse(result.User)
	httpjson.WriteJSON(w, http.StatusOK, response)
	return nil
}

// HandleLogout godoc
// @Summary      Выход из системы
// @Description  Удаление сессии и очистка cookie
// @Tags         auth
// @Produce      json
// @Security     SessionCookie
// @Success      204  "Сессия успешно удалена"
// @Failure 400 {object} httperrors.ErrorResponse
// @Failure 401 {object} httperrors.ErrorResponse
// @Failure 409 {object} httperrors.ErrorResponse
// @Failure 500 {object} httperrors.ErrorResponse
// @Router       /auth/logout [post]
func (d *AuthDeliveryHttpImpl) HandleLogout(w http.ResponseWriter, r *http.Request) {
	sessionCookie, err := r.Cookie(cookie.SessionCookieName)
	if err != nil {
		d.log.ErrorContext(r.Context(), "HandleLogout failed", logger.Error(err))

		httperrors.WriteError(w, httperrors.NewUnauthorized("Invalid session"))
		return
	}

	sessionID, err := uuid.Parse(sessionCookie.Value)
	if err != nil {
		d.log.ErrorContext(r.Context(), "HandleLogout failed", logger.Error(err))

		httperrors.WriteError(w, httperrors.NewUnauthorized("Invalid session"))
		return
	}

	if err := d.authUsecase.Logout(r.Context(), sessionID); err != nil {
		d.log.ErrorContext(r.Context(), "HandleLogout failed", logger.Error(err))

		httperrors.WriteError(w, httperrors.NewInternalError("Something went wrong", err))
		return
	}

	d.sessionDisconnecter.DisconnectSession(sessionID)

	cookie.ClearSessionCookie(w, r)
	w.WriteHeader(http.StatusNoContent)
}

// HandleMe godoc
// @Summary      Текущий пользователь
// @Description  Получение информации о текущем авторизованном пользователе
// @Tags         auth
// @Produce      json
// @Security     SessionCookie
// @Success      200  {object} UserResponse
// @Failure 400 {object} httperrors.ErrorResponse
// @Failure 401 {object} httperrors.ErrorResponse
// @Failure 409 {object} httperrors.ErrorResponse
// @Failure 500 {object} httperrors.ErrorResponse
// @Router       /auth/me [get]
func (d *AuthDeliveryHttpImpl) HandleMe(w http.ResponseWriter, r *http.Request) {
	userID, ok := middleware.UserIDFromContext(r.Context())
	if !ok {
		httperrors.WriteError(w, httperrors.NewUnauthorized("Invalid session"))
		return
	}

	result, err := d.authUsecase.GetMe(r.Context(), userID)
	if err != nil {
		d.log.ErrorContext(r.Context(), "HandleMe failed", logger.Error(err))

		if errors.Is(err, models.ErrUserNotFound) {
			httperrors.WriteError(w, httperrors.NewUnauthorized("User not found"))
			return
		}
		httperrors.WriteError(w, httperrors.NewInternalError("Something went wrong", err))
		return
	}

	response := ModelToUserResponse(result.User)
	httpjson.WriteJSON(w, http.StatusOK, response)
}
