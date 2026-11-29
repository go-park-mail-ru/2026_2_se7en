package middleware

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/go-park-mail-ru/2026_2_se7en/internal/infrastructure/http/cookie"
	"github.com/go-park-mail-ru/2026_2_se7en/internal/infrastructure/http/httperrors"
	httpmiddleware "github.com/go-park-mail-ru/2026_2_se7en/internal/infrastructure/http/middleware"
	"github.com/go-park-mail-ru/2026_2_se7en/internal/infrastructure/http/observability/logger"
	authv1 "github.com/go-park-mail-ru/2026_2_se7en/proto/auth/v1"
	"github.com/google/uuid"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

const sessionCheckTimeout = 3 * time.Second

type SessionChecker interface {
	CheckSession(context.Context, *authv1.CheckSessionRequest, ...grpc.CallOption) (*authv1.CheckSessionResponse, error)
}

type AuthMiddleware struct {
	log            *slog.Logger
	sessionChecker SessionChecker
	next           http.Handler
}

func NewAuthMiddleware(sessionChecker SessionChecker, next http.Handler, baseLog *slog.Logger) http.Handler {
	return &AuthMiddleware{
		log:            logger.Scope(baseLog, logger.LayerMiddleware, logger.ModuleAuth),
		sessionChecker: sessionChecker,
		next:           next,
	}
}

func (m *AuthMiddleware) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	sessionCookie, err := r.Cookie(cookie.SessionCookieName)
	if err != nil || sessionCookie.Value == "" {
		httperrors.WriteError(w, httperrors.NewUnauthorized("Session cookie is missing"))
		return
	}

	sessionID, err := uuid.Parse(sessionCookie.Value)
	if err != nil {
		httperrors.WriteError(w, httperrors.NewUnauthorized("Invalid session cookie"))
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), sessionCheckTimeout)
	defer cancel()
	response, err := m.sessionChecker.CheckSession(ctx, &authv1.CheckSessionRequest{
		SessionId:        sessionID.String(),
		ExtendSessionTtl: true,
	})
	if err != nil {
		if status.Code(err) == codes.Unauthenticated || status.Code(err) == codes.InvalidArgument {
			httperrors.WriteError(w, httperrors.NewUnauthorized("Invalid or expired session"))
			return
		}
		m.log.ErrorContext(r.Context(), "session check failed", logger.Error(err))
		httperrors.WriteError(w, httperrors.NewServiceUnavailable("Authentication service is unavailable", err))
		return
	}

	if response == nil || response.GetExpiresAt() == nil || response.GetExpiresAt().CheckValid() != nil {
		err := status.Error(codes.Internal, "authentication service returned incomplete session data")
		m.log.ErrorContext(r.Context(), "session check failed", logger.Error(err))
		httperrors.WriteError(w, httperrors.NewInternalError("Invalid session response", err))
		return
	}
	userID, err := uuid.Parse(response.GetUserId())
	if err != nil || userID == uuid.Nil {
		err = status.Error(codes.Internal, "authentication service returned invalid user ID")
		m.log.ErrorContext(r.Context(), "session check failed", logger.Error(err))
		httperrors.WriteError(w, httperrors.NewInternalError("Invalid session response", err))
		return
	}

	ttl := time.Until(response.GetExpiresAt().AsTime())
	if ttl <= 0 {
		httperrors.WriteError(w, httperrors.NewUnauthorized("Invalid or expired session"))
		return
	}
	cookie.SetSessionCookie(w, r, sessionID.String(), ttl)

	authCtx := httpmiddleware.NewAuthContext(
		httpmiddleware.NewSessionContext(r.Context(), sessionID),
		userID,
	)
	authCtx = logger.WithUserID(authCtx, userID.String())
	m.next.ServeHTTP(w, r.WithContext(authCtx))
}
