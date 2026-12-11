package register

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/go-park-mail-ru/2026_2_se7en/internal/auth/models"
	"github.com/go-park-mail-ru/2026_2_se7en/internal/infrastructure/http/cookie"
	"github.com/go-park-mail-ru/2026_2_se7en/internal/infrastructure/http/httperrors"
	httpjson "github.com/go-park-mail-ru/2026_2_se7en/internal/infrastructure/http/json"
	"github.com/google/uuid"
)

type mockRegisterUsecase struct {
	calls  int
	result *models.UserWithSession
	err    error
}

func (m *mockRegisterUsecase) Register(ctx context.Context, user *models.User, password string) (*models.UserWithSession, error) {
	m.calls++
	return m.result, m.err
}

func TestRegisterDelivery_Success(t *testing.T) {
	mockUC := &mockRegisterUsecase{
		result: &models.UserWithSession{
			User: &models.User{
				ID:    uuid.New(),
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

	delivery := NewRegisterDeliveryHttpImpl(mockUC, slog.Default())

	reqData := &RegisterRequest{
		Email:     "test@example.com",
		Password:  "password123",
		Nickname:  "testnick",
		FirstName: "Test",
	}

	req := httptest.NewRequest(http.MethodPost, "/auth/register", nil)
	rec := httptest.NewRecorder()

	appErr := delivery.HandleRegister(rec, req, reqData)

	if appErr != nil {
		t.Fatalf("expected no error, got %v", appErr)
	}
	if rec.Code != http.StatusCreated {
		t.Errorf("expected status 201, got %d. Body: %s", rec.Code, rec.Body.String())
	}

	cookies := rec.Result().Cookies()
	if len(cookies) == 0 || cookies[0].Name != cookie.SessionCookieName {
		t.Errorf("expected session cookie to be set")
	}

	var resp RegisterResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("failed to unmarshal response: %v", err)
	}
	if resp.Email != "test@example.com" {
		t.Errorf("expected email in response, got %s", resp.Email)
	}
}

func TestRegisterDelivery_Validation(t *testing.T) {
	tests := []struct {
		name string
		req  *RegisterRequest
	}{
		{
			name: "short password",
			req:  &RegisterRequest{Email: "test@example.com", Password: "123", Nickname: "testnick", FirstName: "Test"},
		},
		{
			name: "invalid nickname",
			req:  &RegisterRequest{Email: "test@example.com", Password: "password123", Nickname: "ab", FirstName: "Test"},
		},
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

func TestRegisterDelivery_EmailConflict(t *testing.T) {
	mockUC := &mockRegisterUsecase{err: models.ErrEmailTaken}
	delivery := NewRegisterDeliveryHttpImpl(mockUC, slog.Default())

	reqData := &RegisterRequest{
		Email:     "test@example.com",
		Password:  "password123",
		Nickname:  "testnick",
		FirstName: "Test",
	}

	req := httptest.NewRequest(http.MethodPost, "/auth/register", nil)
	rec := httptest.NewRecorder()

	appErr := delivery.HandleRegister(rec, req, reqData)

	if appErr == nil || appErr.Status != http.StatusConflict {
		t.Errorf("expected status 409, got %d", rec.Code)
	}
}

func TestRegisterRejectsInvalidPhoneBeforeUsecase(t *testing.T) {
	for _, phone := range []string{"+12", "123456789", "+1234567890123456", "+12345x7890"} {
		t.Run(phone, func(t *testing.T) {
			uc := &mockRegisterUsecase{}
			delivery := NewRegisterDeliveryHttpImpl(uc, slog.Default())
			body, err := json.Marshal(RegisterRequest{Email: "phone@example.com", Password: "password123", Nickname: "phoneuser", FirstName: "Test", PhoneNumber: &phone})
			if err != nil {
				t.Fatal(err)
			}
			req := httptest.NewRequest(http.MethodPost, "/auth/register", bytes.NewReader(body))
			response := httptest.NewRecorder()
			httpjson.NewJSONDecoder(delivery.HandleRegister, slog.Default()).ServeHTTP(response, req)
			if response.Code != http.StatusBadRequest {
				t.Fatalf("status=%d body=%s", response.Code, response.Body.String())
			}
			var result httperrors.ErrorResponse
			if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
				t.Fatal(err)
			}
			if len(result.Details) != 1 || result.Details[0].Field != "phone_number" {
				t.Fatalf("details=%+v", result.Details)
			}
			if uc.calls != 0 {
				t.Fatal("invalid phone reached usecase")
			}
		})
	}
}
