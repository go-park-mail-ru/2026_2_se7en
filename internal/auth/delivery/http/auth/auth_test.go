package auth

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/go-park-mail-ru/2026_2_se7en/internal/auth/models"
	"github.com/go-park-mail-ru/2026_2_se7en/internal/infrastructure/http/cookie"
	"github.com/go-park-mail-ru/2026_2_se7en/internal/infrastructure/http/middleware"
	"github.com/google/uuid"
)

type mockAuthUsecase struct {
	loginResult *models.UserWithSession
	loginErr    error
	meResult    *models.UserWithSession
	meErr       error
	logoutErr   error
	loginEmail  string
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
	return nil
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
