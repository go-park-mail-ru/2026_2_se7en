package auth

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-park-mail-ru/2026_2_se7en/internal/auth/models"
	"github.com/go-park-mail-ru/2026_2_se7en/internal/infrastructure/http/cookie"
	"github.com/go-park-mail-ru/2026_2_se7en/internal/infrastructure/http/httperrors"
	httpjson "github.com/go-park-mail-ru/2026_2_se7en/internal/infrastructure/http/json"
	"github.com/go-park-mail-ru/2026_2_se7en/internal/infrastructure/http/middleware"
	"github.com/google/uuid"
)

type mockAuthUsecase struct {
	loginResult    *models.UserWithSession
	loginErr       error
	meResult       *models.UserWithSession
	meErr          error
	logoutErr      error
	loginEmail     string
	updatePassword func(uuid.UUID, string, string) error
}

type mockSessionDisconnecter struct {
	called    bool
	sessionID uuid.UUID
}

func (m *mockSessionDisconnecter) DisconnectSession(sessionID uuid.UUID) {
	m.called = true
	m.sessionID = sessionID
}

func (m *mockAuthUsecase) Login(ctx context.Context, email, password string) (*models.UserWithSession, error) {
	m.loginEmail = email
	return m.loginResult, m.loginErr
}

func (m *mockAuthUsecase) GetMe(ctx context.Context, userID uuid.UUID) (*models.UserWithSession, error) {
	return m.meResult, m.meErr
}

func (m *mockAuthUsecase) Logout(ctx context.Context, sessionID uuid.UUID) error {
	return m.logoutErr
}

func (m *mockAuthUsecase) UpdatePassword(ctx context.Context, userID uuid.UUID, oldPassword, newPassword string) error {
	return m.updatePassword(userID, oldPassword, newPassword)
}

func TestAuthDelivery_HandleLogin_Success(t *testing.T) {
	userID := uuid.New()
	mockUC := &mockAuthUsecase{
		loginResult: &models.UserWithSession{
			User: &models.User{
				ID:    userID,
				Email: "test@example.com",
				Profile: &models.Profile{
					ID:        uuid.New(),
					Nickname:  "testnick",
					FirstName: "Test",
				},
			},
			SessionID: uuid.New(),
		},
	}
	delivery := NewAuthDeliveryHttpImpl(mockUC, &mockSessionDisconnecter{}, slog.Default())

	reqData := &LoginRequest{
		Email:    "  TEST@EXAMPLE.COM  ",
		Password: "password123",
	}

	reqData.IsValid()

	req := httptest.NewRequest(http.MethodPost, "/auth/login", nil)
	rec := httptest.NewRecorder()

	appErr := delivery.HandleLogin(rec, req, reqData)

	if appErr != nil {
		t.Fatalf("expected no error, got %v", appErr)
	}
	if rec.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d. Body: %s", rec.Code, rec.Body.String())
	}
	if mockUC.loginEmail != "test@example.com" {
		t.Errorf("expected normalized email 'test@example.com', got %q", mockUC.loginEmail)
	}

	cookies := rec.Result().Cookies()
	if len(cookies) == 0 || cookies[0].Name != cookie.SessionCookieName {
		t.Errorf("expected session cookie to be set")
	}

	var resp UserResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("failed to unmarshal response: %v", err)
	}
	if resp.Email != "test@example.com" || resp.Profile.Nickname != "testnick" {
		t.Errorf("unexpected response data: %+v", resp)
	}
}

func TestAuthDelivery_HandleLogin_InvalidCredentials(t *testing.T) {
	mockUC := &mockAuthUsecase{loginErr: models.ErrInvalidCredentials}
	delivery := NewAuthDeliveryHttpImpl(mockUC, &mockSessionDisconnecter{}, slog.Default())

	reqData := &LoginRequest{
		Email:    "test@example.com",
		Password: "wrongpassword",
	}

	req := httptest.NewRequest(http.MethodPost, "/auth/login", nil)
	rec := httptest.NewRecorder()

	appErr := delivery.HandleLogin(rec, req, reqData)

	if appErr == nil || appErr.Status != http.StatusUnauthorized {
		t.Errorf("expected status 401, got %d", rec.Code)
	}
}

func TestAuthDelivery_HandleLogin_Validation(t *testing.T) {
	tests := []struct {
		name string
		req  *LoginRequest
	}{
		{"empty password", &LoginRequest{Email: "test@example.com", Password: ""}},
		{"short password", &LoginRequest{Email: "test@example.com", Password: "123"}},
		{"invalid email format", &LoginRequest{Email: "bad-email", Password: "password123"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			details := tt.req.IsValid()
			if len(details) == 0 {
				t.Errorf("expected validation errors, got none")
			}
		})
	}
}

func TestAuthDelivery_HandleMe_Success(t *testing.T) {
	userID := uuid.New()
	mockUC := &mockAuthUsecase{
		meResult: &models.UserWithSession{
			User: &models.User{
				ID:    userID,
				Email: "test@example.com",
				Profile: &models.Profile{
					FirstName: "TestUser",
				},
			},
		},
	}
	delivery := NewAuthDeliveryHttpImpl(mockUC, &mockSessionDisconnecter{}, slog.Default())

	req := httptest.NewRequest(http.MethodGet, "/auth/me", nil)
	req = req.WithContext(middleware.NewAuthContext(req.Context(), userID))
	rec := httptest.NewRecorder()

	delivery.HandleMe(rec, req)

	if rec.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d", rec.Code)
	}

	var resp UserResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("failed to unmarshal response: %v", err)
	}
	if resp.Profile.FirstName != "TestUser" {
		t.Errorf("expected FirstName 'TestUser', got %s", resp.Profile.FirstName)
	}
}

func TestAuthDelivery_HandleMe_MissingAuth(t *testing.T) {
	delivery := NewAuthDeliveryHttpImpl(&mockAuthUsecase{}, &mockSessionDisconnecter{}, slog.Default())
	req := httptest.NewRequest(http.MethodGet, "/auth/me", nil)
	rec := httptest.NewRecorder()

	delivery.HandleMe(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Errorf("expected status 401, got %d", rec.Code)
	}
}

func TestAuthDelivery_HandleLogout_Success(t *testing.T) {
	sessionID := uuid.New()
	mockUC := &mockAuthUsecase{}
	disconnecter := &mockSessionDisconnecter{}
	delivery := NewAuthDeliveryHttpImpl(mockUC, disconnecter, slog.Default())

	req := httptest.NewRequest(http.MethodPost, "/auth/logout", nil)
	req.AddCookie(&http.Cookie{Name: cookie.SessionCookieName, Value: sessionID.String()})
	rec := httptest.NewRecorder()

	delivery.HandleLogout(rec, req)

	if rec.Code != http.StatusNoContent {
		t.Errorf("expected status 204, got %d", rec.Code)
	}
	if !disconnecter.called || disconnecter.sessionID != sessionID {
		t.Errorf("expected session %s to be disconnected, got called=%t session=%s", sessionID, disconnecter.called, disconnecter.sessionID)
	}

	cookies := rec.Result().Cookies()
	if len(cookies) == 0 || cookies[0].MaxAge != -1 {
		t.Errorf("expected cookie to be cleared (MaxAge=-1)")
	}
}

func TestAuthDelivery_HandleLogout_Errors(t *testing.T) {
	tests := []struct {
		name       string
		cookieVal  string
		mockErr    error
		wantStatus int
	}{
		{"no cookie", "", nil, http.StatusUnauthorized},
		{"invalid uuid", "not-a-uuid", nil, http.StatusUnauthorized},
		{"db error", uuid.New().String(), errors.New("db down"), http.StatusInternalServerError},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mockUC := &mockAuthUsecase{logoutErr: tt.mockErr}
			delivery := NewAuthDeliveryHttpImpl(mockUC, &mockSessionDisconnecter{}, slog.Default())

			req := httptest.NewRequest(http.MethodPost, "/auth/logout", nil)
			if tt.cookieVal != "" {
				req.AddCookie(&http.Cookie{Name: cookie.SessionCookieName, Value: tt.cookieVal})
			}
			rec := httptest.NewRecorder()

			delivery.HandleLogout(rec, req)

			if rec.Code != tt.wantStatus {
				t.Errorf("%s: expected status %d, got %d", tt.name, tt.wantStatus, rec.Code)
			}
		})
	}
}

func TestAuthDelivery_HandleUpdatePassword(t *testing.T) {
	const valid = `{"old_password":"old-password","new_password":"new-password"}`
	userID := uuid.New()
	for _, tc := range []struct {
		name     string
		body     string
		guest    bool
		wantCall bool
		err      error
		status   int
		reason   string
	}{
		{name: "success", body: valid, wantCall: true, status: http.StatusNoContent},
		{name: "no session", body: valid, guest: true, status: http.StatusUnauthorized},
		{name: "missing old password", body: `{"new_password":"new-password"}`, status: http.StatusBadRequest, reason: "required"},
		{name: "short new password", body: `{"old_password":"old-password","new_password":"abc"}`, status: http.StatusBadRequest, reason: "invalid_length"},
		{name: "wrong old password", body: valid, wantCall: true, err: models.ErrInvalidCredentials, status: http.StatusBadRequest, reason: "invalid_old_password"},
		{name: "storage failure", body: valid, wantCall: true, err: errors.New("private database error"), status: http.StatusInternalServerError},
	} {
		t.Run(tc.name, func(t *testing.T) {
			called := false
			uc := &mockAuthUsecase{updatePassword: func(id uuid.UUID, oldPassword, newPassword string) error {
				if called || id != userID || oldPassword != "old-password" || newPassword != "new-password" {
					t.Fatal("unexpected password update")
				}
				called = true
				return tc.err
			}}
			delivery := NewAuthDeliveryHttpImpl(uc, nil, slog.Default())
			handler := httpjson.NewJSONDecoder(delivery.HandleUpdatePassword, slog.Default())
			req := httptest.NewRequest(http.MethodPatch, "/profile/password", strings.NewReader(tc.body))
			if !tc.guest {
				req = req.WithContext(middleware.NewAuthContext(req.Context(), userID))
			}
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, req)
			if rec.Code != tc.status || called != tc.wantCall {
				t.Fatalf("status %d, called %t, response %s", rec.Code, called, rec.Body)
			}
			if tc.status == http.StatusNoContent {
				if rec.Body.Len() != 0 {
					t.Fatal("expected an empty response")
				}
				return
			}
			var resp httperrors.ErrorResponse
			if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
				t.Fatal(err)
			}
			if tc.reason != "" && (len(resp.Details) != 1 || resp.Details[0].Reason != tc.reason) {
				t.Fatalf("unexpected validation details: %+v", resp.Details)
			}
			if tc.err == models.ErrInvalidCredentials && resp.Details[0].Field != "old_password" {
				t.Fatalf("wrong field: %s", resp.Details[0].Field)
			}
			if tc.status == http.StatusInternalServerError && strings.Contains(rec.Body.String(), tc.err.Error()) {
				t.Fatal("response exposed internal error")
			}
		})
	}
}
