package middleware

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/go-park-mail-ru/2026_2_se7en/internal/infrastructure/http/cookie"
	httpmiddleware "github.com/go-park-mail-ru/2026_2_se7en/internal/infrastructure/http/middleware"
	"github.com/go-park-mail-ru/2026_2_se7en/internal/messenger/models"
	"github.com/google/uuid"
)

type checkSessionFunc func(context.Context, uuid.UUID, bool) (uuid.UUID, time.Time, error)

func (f checkSessionFunc) CheckSession(ctx context.Context, id uuid.UUID, extend bool) (uuid.UUID, time.Time, error) {
	return f(ctx, id, extend)
}

func TestSessionMiddlewarePassesIdentityAndRenewsCookie(t *testing.T) {
	user, session := uuid.New(), uuid.New()
	checked, handled := false, false
	check := checkSessionFunc(func(_ context.Context, id uuid.UUID, extend bool) (uuid.UUID, time.Time, error) {
		checked = true
		if id != session || !extend {
			t.Fatalf("check session id=%v extend=%v", id, extend)
		}
		return user, time.Now().Add(time.Hour), nil
	})
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		handled = true
		u, ok := httpmiddleware.UserIDFromContext(r.Context())
		if !ok || u != user {
			t.Fatalf("user %v present=%v", u, ok)
		}
		s, ok := httpmiddleware.SessionIDFromContext(r.Context())
		if !ok || s != session {
			t.Fatalf("session %v present=%v", s, ok)
		}
		w.WriteHeader(http.StatusNoContent)
	})
	req := httptest.NewRequest(http.MethodGet, "https://messenger.test/chats", nil)
	req.AddCookie(&http.Cookie{Name: cookie.SessionCookieName, Value: session.String()})
	rec := httptest.NewRecorder()
	NewAuthMiddleware(check, next, slog.Default()).ServeHTTP(rec, req)
	if !checked || !handled || rec.Code != http.StatusNoContent {
		t.Fatalf("checked %v handled %v response %d", checked, handled, rec.Code)
	}
	refreshed := rec.Result().Cookies()
	if len(refreshed) != 1 {
		t.Fatalf("cookies: %+v", refreshed)
	}
	c := refreshed[0]
	if c.Name != cookie.SessionCookieName || c.Value != session.String() || c.MaxAge <= 0 || c.MaxAge > 3600 || !c.HttpOnly || !c.Secure {
		t.Fatalf("refreshed cookie %+v", c)
	}
}

func TestSessionMiddlewareRejectsInvalidOrUnavailableSessions(t *testing.T) {
	session, user := uuid.New(), uuid.New()
	for _, tc := range []struct {
		name, token string
		checkErr    error
		id          uuid.UUID
		ttl         time.Duration
		status      int
		code        string
	}{
		{"no cookie", "", nil, uuid.Nil, 0, 401, "UNAUTHORIZED"},
		{"malformed cookie", "not-a-uuid", nil, uuid.Nil, 0, 401, "UNAUTHORIZED"},
		{"session gone", session.String(), models.ErrSessionNotFound, uuid.Nil, 0, 401, "UNAUTHORIZED"},
		{"expired", session.String(), nil, user, -time.Minute, 401, "UNAUTHORIZED"},
		{"empty identity", session.String(), nil, uuid.Nil, time.Hour, 500, "INTERNAL_ERROR"},
		{"unreachable", session.String(), models.ErrSessionServiceUnavailable, uuid.Nil, 0, 503, "SERVICE_UNAVAILABLE"},
		{"timeout", session.String(), models.ErrSessionCheckTimeout, uuid.Nil, 0, 504, "GATEWAY_TIMEOUT"},
		{"unexpected error", session.String(), errors.New("repository failed"), uuid.Nil, 0, 500, "INTERNAL_ERROR"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/chats", nil)
			if tc.token != "" {
				req.AddCookie(&http.Cookie{Name: cookie.SessionCookieName, Value: tc.token})
			}
			checked := false
			check := checkSessionFunc(func(_ context.Context, id uuid.UUID, extend bool) (uuid.UUID, time.Time, error) {
				checked = true
				if id != session || !extend {
					t.Fatalf("check session id=%v extend=%v", id, extend)
				}
				return tc.id, time.Now().Add(tc.ttl), tc.checkErr
			})
			next := http.HandlerFunc(func(http.ResponseWriter, *http.Request) { t.Fatal("request reached protected handler") })
			rec := httptest.NewRecorder()
			NewAuthMiddleware(check, next, slog.Default()).ServeHTTP(rec, req)
			var body struct {
				Code string `json:"code"`
			}
			if rec.Code != tc.status || json.Unmarshal(rec.Body.Bytes(), &body) != nil || body.Code != tc.code {
				t.Fatalf("response %d %s", rec.Code, rec.Body.String())
			}
			if checked != (tc.token == session.String()) || rec.Header().Get("Set-Cookie") != "" {
				t.Fatalf("checked=%v cookies=%v", checked, rec.Result().Cookies())
			}
		})
	}
}
