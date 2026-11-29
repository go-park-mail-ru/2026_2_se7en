package middleware

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/go-park-mail-ru/2026_2_se7en/internal/infrastructure/http/cookie"
	"github.com/go-park-mail-ru/2026_2_se7en/internal/infrastructure/http/httperrors"
	httpmiddleware "github.com/go-park-mail-ru/2026_2_se7en/internal/infrastructure/http/middleware"
	"github.com/go-park-mail-ru/2026_2_se7en/internal/infrastructure/http/observability/logger"
	"github.com/google/uuid"

	"github.com/go-park-mail-ru/2026_2_se7en/internal/auth/models"
)

type SessionRepository interface {
	GetSessionUser(ctx context.Context, sessionID uuid.UUID) (*models.SessionUser, error)
	ExtendSession(ctx context.Context, sessionID uuid.UUID, expiresAt time.Time) error
}

type AuthMiddleware struct {
	log *slog.Logger

	sessionRepo SessionRepository
	next        http.Handler
}

func NewAuthMiddleware(sessionRepo SessionRepository, next http.Handler, baseLog *slog.Logger) http.Handler {
	return &AuthMiddleware{
		log: logger.Scope(baseLog, logger.LayerMiddleware, logger.ModuleAuth),

		sessionRepo: sessionRepo,
		next:        next,
	}
}

func (m *AuthMiddleware) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	sessionCookie, err := r.Cookie(cookie.SessionCookieName)
	if err != nil || sessionCookie.Value == "" {
		m.log.DebugContext(r.Context(), "session cookie missing")

		httperrors.WriteError(w, httperrors.NewUnauthorized("Session cookie is missing"))
		return
	}

	sessionID, err := uuid.Parse(sessionCookie.Value)
	if err != nil {
		m.log.WarnContext(r.Context(), "invalid session cookie")
		httperrors.WriteError(w, httperrors.NewUnauthorized("Invalid session cookie"))
		return
	}

	sessionUser, err := m.sessionRepo.GetSessionUser(r.Context(), sessionID)
	if err != nil {
		if errors.Is(err, models.ErrSessionNotFound) {
			m.log.WarnContext(r.Context(), "session expired or not found")
			httperrors.WriteError(w, httperrors.NewUnauthorized("Invalid or expired session"))
		} else {
			m.log.ErrorContext(r.Context(), "session lookup failed", logger.Error(err))
			httperrors.WriteError(w, httperrors.NewInternalError("Internal server error", err))
		}
		return
	}
	if sessionUser == nil {
		err := models.ErrSessionUserMissing
		m.log.ErrorContext(r.Context(), "session lookup failed", logger.Error(err))
		httperrors.WriteError(w, httperrors.NewInternalError("Internal server error", err))
		return
	}
	userID := sessionUser.UserID

	newExpiresAt := time.Now().Add(models.SessionTTL)
	if err := m.sessionRepo.ExtendSession(r.Context(), sessionID, newExpiresAt); err != nil {
		if errors.Is(err, models.ErrSessionNotFound) {
			m.log.WarnContext(r.Context(), "session expired or not found")
			httperrors.WriteError(w, httperrors.NewUnauthorized("Invalid or expired session"))
		} else {
			m.log.ErrorContext(r.Context(), "session lookup failed", logger.Error(err))
			httperrors.WriteError(w, httperrors.NewInternalError("Internal server error", err))
		}
		return
	}

	cookie.SetSessionCookie(w, r, sessionCookie.Value, models.SessionTTL)

	authCtx := httpmiddleware.NewAuthContext(httpmiddleware.NewSessionContext(r.Context(), sessionID), userID)

	authCtx = logger.WithUserID(authCtx, userID.String())

	m.next.ServeHTTP(w, r.WithContext(authCtx))
}
