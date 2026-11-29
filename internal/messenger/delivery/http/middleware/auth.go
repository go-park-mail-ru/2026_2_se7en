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
	"github.com/go-park-mail-ru/2026_2_se7en/internal/messenger/models"
	"github.com/google/uuid"
)

type SessionClient interface {
	CheckSession(ctx context.Context, sessionID uuid.UUID, extendTTL bool) (uuid.UUID, time.Time, error)
}

type AuthMiddleware struct {
	log *slog.Logger

	sessionClient SessionClient
	next          http.Handler
}

func NewAuthMiddleware(sessionClient SessionClient, next http.Handler, baseLog *slog.Logger) http.Handler {
	return &AuthMiddleware{
		log:           logger.Scope(baseLog, logger.LayerMiddleware, logger.ModuleAuth),
		sessionClient: sessionClient,
		next:          next,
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

	userID, expiresAt, err := m.sessionClient.CheckSession(r.Context(), sessionID, true)
	if err != nil {
		if errors.Is(err, context.Canceled) {
			return
		}

		switch {
		case errors.Is(err, models.ErrSessionNotFound):
			httperrors.WriteError(w, httperrors.NewUnauthorized("Invalid or expired session"))

		case errors.Is(err, models.ErrSessionServiceUnavailable):
			m.log.ErrorContext(r.Context(), "auth unavailable", logger.Error(err))
			httperrors.WriteError(w, httperrors.NewServiceUnavailable("Authentication service is unavailable", err))

		case errors.Is(err, models.ErrSessionCheckTimeout):
			m.log.ErrorContext(r.Context(), "auth timeout", logger.Error(err))
			httperrors.WriteError(w, httperrors.NewGatewayTimeout("Authentication service timed out", err))

		default:
			m.log.ErrorContext(r.Context(), "session check failed", logger.Error(err))
			httperrors.WriteError(w, httperrors.NewInternalError("Could not verify session", err))
		}
		return
	}

	if userID == uuid.Nil {
		err := errors.New("auth returned empty user_id")
		m.log.ErrorContext(r.Context(), "invalid auth response", logger.Error(err))
		httperrors.WriteError(w, httperrors.NewInternalError("Could not verify session", err))
		return
	}

	remainingTTL := time.Until(expiresAt)
	if remainingTTL <= 0 {
		httperrors.WriteError(w, httperrors.NewUnauthorized("Invalid or expired session"))
		return
	}

	cookie.SetSessionCookie(w, r, sessionCookie.Value, remainingTTL)

	authCtx := httpmiddleware.NewSessionContext(r.Context(), sessionID)
	authCtx = httpmiddleware.NewAuthContext(authCtx, userID)
	authCtx = logger.WithUserID(authCtx, userID.String())

	m.next.ServeHTTP(w, r.WithContext(authCtx))
}
