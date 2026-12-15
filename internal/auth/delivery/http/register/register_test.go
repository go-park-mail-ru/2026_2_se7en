package register

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/go-park-mail-ru/2026_2_se7en/internal/auth/models"
	"github.com/go-park-mail-ru/2026_2_se7en/internal/infrastructure/http/cookie"
	"github.com/google/uuid"
)

type mockRegisterUsecase struct {
	result    *models.UserWithSession
	challenge *models.RegistrationChallenge
	err       error
}

func (m *mockRegisterUsecase) Begin(context.Context, *models.User, string) (*models.RegistrationChallenge, error) {
	return m.challenge, m.err
}
func (m *mockRegisterUsecase) Resend(context.Context, uuid.UUID) (*models.RegistrationChallenge, error) {
	return m.challenge, m.err
}
func (m *mockRegisterUsecase) Verify(context.Context, uuid.UUID, string) (*models.UserWithSession, error) {
	return m.result, m.err
}

func TestRegisterStartsWithoutSession(t *testing.T) {
	uc := &mockRegisterUsecase{challenge: &models.RegistrationChallenge{RegistrationID: uuid.New(), Email: "test@example.com"}}
	delivery := NewRegisterDeliveryHttpImpl(uc)
	rec := httptest.NewRecorder()
	if err := delivery.HandleRegister(rec, httptest.NewRequest("POST", "/auth/register", nil), &RegisterRequest{}); err != nil {
		t.Fatal(err)
	}
	if rec.Code != http.StatusAccepted || len(rec.Result().Cookies()) != 0 {
		t.Fatal("registration must not create a session")
	}
	var challenge models.RegistrationChallenge
	if err := json.Unmarshal(rec.Body.Bytes(), &challenge); err != nil || challenge.RegistrationID != uc.challenge.RegistrationID {
		t.Fatal("missing challenge")
	}
}
func TestVerifySetsSession(t *testing.T) {
	uc := &mockRegisterUsecase{result: &models.UserWithSession{User: &models.User{ID: uuid.New(), Email: "test@example.com", Profile: &models.Profile{Nickname: "testnick"}}, SessionID: uuid.New()}}
	delivery := NewRegisterDeliveryHttpImpl(uc)
	rec := httptest.NewRecorder()
	if err := delivery.HandleVerify(rec, httptest.NewRequest("POST", "/auth/register/verify", nil), &VerifyRequest{}); err != nil {
		t.Fatal(err)
	}
	cookies := rec.Result().Cookies()
	if rec.Code != 201 || len(cookies) != 1 || cookies[0].Name != cookie.SessionCookieName || cookies[0].Value != uc.result.SessionID.String() {
		t.Fatal("missing session after confirmation")
	}
}
func TestRegistrationErrorsNeverSetSession(t *testing.T) {
	for _, tc := range []struct {
		err    error
		status int
		code   string
	}{
		{models.ErrEmailTaken, 409, "EMAIL_TAKEN"}, {models.ErrNicknameTaken, 409, "NICKNAME_TAKEN"},
		{models.ErrCodeExpired, 400, "CODE_EXPIRED"}, {models.ErrCodeInvalid, 400, "CODE_INVALID"},
		{models.ErrCodeAttempts, 400, "CODE_ATTEMPTS_EXHAUSTED"}, {models.ErrRegistrationNotFound, 404, "REGISTRATION_NOT_FOUND"},
		{models.ErrResendTooSoon, 429, "RESEND_TOO_SOON"}, {models.ErrMailUnavailable, 503, "MAIL_UNAVAILABLE"},
	} {
		t.Run(tc.code, func(t *testing.T) {
			rec := httptest.NewRecorder()
			delivery := NewRegisterDeliveryHttpImpl(&mockRegisterUsecase{err: tc.err})
			err := delivery.HandleVerify(rec, httptest.NewRequest("POST", "/auth/register/verify", nil), &VerifyRequest{})
			if err == nil || err.Status != tc.status || err.Code != tc.code || len(rec.Result().Cookies()) != 0 {
				t.Fatalf("unexpected error: %v", err)
			}
			if tc.status == 429 && rec.Header().Get("Retry-After") == "" {
				t.Fatal("missing retry header")
			}
		})
	}
}
func TestVerificationValidation(t *testing.T) {
	for _, code := range []string{"", "12345", "1234567", "abcdef", "１２３４５６", "123 56"} {
		if len((&VerifyRequest{RegistrationID: uuid.New(), Code: code}).IsValid()) == 0 {
			t.Fatalf("accepted %q", code)
		}
	}
	if len((&VerifyRequest{RegistrationID: uuid.New(), Code: "000012"}).IsValid()) != 0 {
		t.Fatal("leading zero rejected")
	}
	if len((&ChallengeRequest{}).IsValid()) == 0 {
		t.Fatal("empty registration ID accepted")
	}
}

func TestVerificationShowsRemainingAttempts(t *testing.T) {
	for remaining := 4; remaining >= 0; remaining-- {
		t.Run(fmt.Sprint(remaining), func(t *testing.T) {
			wantCode := "CODE_INVALID"
			wantMessage := fmt.Sprintf("Неверный код. Осталось попыток: %d", remaining)
			if remaining == 0 {
				wantCode = "CODE_ATTEMPTS_EXHAUSTED"
				wantMessage = "Попыток не осталось. Запросите новый код"
			}
			uc := &mockRegisterUsecase{err: &models.RegistrationCodeError{Remaining: remaining}}
			delivery := NewRegisterDeliveryHttpImpl(uc)
			err := delivery.HandleVerify(httptest.NewRecorder(), httptest.NewRequest("POST", "/auth/register/verify", nil), &VerifyRequest{})
			if err == nil || err.Status != http.StatusBadRequest || err.Code != wantCode || err.Message != wantMessage {
				t.Fatalf("unexpected verification error: %+v", err)
			}
		})
	}
}
