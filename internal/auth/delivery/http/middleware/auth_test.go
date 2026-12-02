package middleware

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/go-park-mail-ru/2026_2_se7en/internal/auth/models"
	"github.com/go-park-mail-ru/2026_2_se7en/internal/infrastructure/http/cookie"
	httpmiddleware "github.com/go-park-mail-ru/2026_2_se7en/internal/infrastructure/http/middleware"
	"github.com/go-park-mail-ru/2026_2_se7en/internal/infrastructure/http/observability/logger"
	"github.com/google/uuid"
)

type loggingSessionRepo struct{ userID uuid.UUID }

func (r loggingSessionRepo) GetSessionUser(context.Context, uuid.UUID) (*models.SessionUser, error) {
	return &models.SessionUser{UserID: r.userID}, nil
}

func (r loggingSessionRepo) ExtendSession(context.Context, uuid.UUID, time.Time) error { return nil }

func TestAuthKeepsSessionAndLoggingMetadata(t *testing.T) {
	var output bytes.Buffer
	log, _ := logger.New(&output, logger.LevelInfo)
	userID, sessionID := uuid.New(), uuid.New()
	called := false
	handler := httpmiddleware.RequestIDMiddleware(httpmiddleware.AccessLogMiddleware(NewAuthMiddleware(loggingSessionRepo{userID: userID}, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		called = true
		if id, ok := httpmiddleware.UserIDFromContext(r.Context()); !ok || id != userID {
			t.Error("user context lost")
		}
		if id, ok := httpmiddleware.SessionIDFromContext(r.Context()); !ok || id != sessionID {
			t.Error("session context lost")
		}
		log.InfoContext(r.Context(), "service entry")
	}), log), log))
	req := httptest.NewRequest(http.MethodGet, "/api/v1/auth/me", nil)
	req.Header.Set(logger.HeaderRequestID, "request-one")
	req.AddCookie(&http.Cookie{Name: cookie.SessionCookieName, Value: sessionID.String()})
	handler.ServeHTTP(httptest.NewRecorder(), req)
	if !called || !strings.Contains(output.String(), userID.String()) || !strings.Contains(output.String(), `request_id=request-one`) {
		t.Fatalf("metadata lost: %s", output.String())
	}
	for _, entry := range strings.Split(strings.TrimSpace(output.String()), "\n") {
		if !strings.Contains(entry, "user_id="+userID.String()) || !strings.Contains(entry, "request_id=request-one") {
			t.Fatalf("missing API request metadata: %s", entry)
		}
	}
	if strings.Contains(output.String(), sessionID.String()) {
		t.Fatal("session ID leaked")
	}
}
