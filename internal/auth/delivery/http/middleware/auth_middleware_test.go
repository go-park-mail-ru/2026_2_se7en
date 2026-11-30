package middleware

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/go-park-mail-ru/2026_2_se7en/internal/auth/models"
	"github.com/go-park-mail-ru/2026_2_se7en/internal/infrastructure/http/cookie"
	"github.com/google/uuid"
)

type authRepoStub struct {
	user              *models.SessionUser
	getErr, extendErr error
}

func (s authRepoStub) GetSessionUser(context.Context, uuid.UUID) (*models.SessionUser, error) {
	return s.user, s.getErr
}

func (s authRepoStub) ExtendSession(context.Context, uuid.UUID, time.Time) error { return s.extendErr }

func TestAuthMiddlewareFailureBranches(t *testing.T) {
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	next := http.HandlerFunc(func(http.ResponseWriter, *http.Request) { t.Fatal("next should not run") })
	validSession := uuid.New()
	call := func(repo authRepoStub, cookieValue string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		if cookieValue != "" {
			req.AddCookie(&http.Cookie{Name: cookie.SessionCookieName, Value: cookieValue})
		}
		response := httptest.NewRecorder()
		NewAuthMiddleware(repo, next, log).ServeHTTP(response, req)
		return response
	}
	if got := call(authRepoStub{}, ""); got.Code != http.StatusUnauthorized {
		t.Fatalf("missing cookie = %d", got.Code)
	}
	if got := call(authRepoStub{}, "bad-id"); got.Code != http.StatusUnauthorized {
		t.Fatalf("bad cookie = %d", got.Code)
	}
	if got := call(authRepoStub{getErr: models.ErrSessionNotFound}, validSession.String()); got.Code != http.StatusUnauthorized {
		t.Fatalf("expired session = %d", got.Code)
	}
	if got := call(authRepoStub{getErr: errors.New("db")}, validSession.String()); got.Code != http.StatusInternalServerError {
		t.Fatalf("lookup failure = %d", got.Code)
	}
	if got := call(authRepoStub{}, validSession.String()); got.Code != http.StatusInternalServerError {
		t.Fatalf("nil session user = %d", got.Code)
	}
	if got := call(authRepoStub{user: &models.SessionUser{UserID: uuid.New()}, extendErr: models.ErrSessionNotFound}, validSession.String()); got.Code != http.StatusUnauthorized {
		t.Fatalf("expired on extend = %d", got.Code)
	}
	if got := call(authRepoStub{user: &models.SessionUser{UserID: uuid.New()}, extendErr: errors.New("db")}, validSession.String()); got.Code != http.StatusInternalServerError {
		t.Fatalf("extend failure = %d", got.Code)
	}
}
