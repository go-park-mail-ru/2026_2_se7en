package register

import (
	"errors"
	"fmt"
	"net/http"

	"github.com/go-park-mail-ru/2026_2_se7en/internal/auth/models"
	"github.com/go-park-mail-ru/2026_2_se7en/internal/infrastructure/http/cookie"
	"github.com/go-park-mail-ru/2026_2_se7en/internal/infrastructure/http/httperrors"
	httpjson "github.com/go-park-mail-ru/2026_2_se7en/internal/infrastructure/http/json"
)

type RegisterDeliveryHttpImpl struct {
	registerUsecase RegisterUsecase
}

func NewRegisterDeliveryHttpImpl(uc RegisterUsecase) *RegisterDeliveryHttpImpl {
	return &RegisterDeliveryHttpImpl{registerUsecase: uc}
}

// HandleRegister godoc
// @Summary      Регистрация пользователя
// @Description  Регистрация нового пользователя с автоматическим входом
// @Tags         auth
// @Accept       json
// @Produce      json
// @Param        request body RegisterRequest true "Данные для регистрации"
// @Success      201  {object} RegisterResponse
// @Failure      400  {object} httperrors.ErrorResponse
// @Failure      409  {object} httperrors.ErrorResponse
// @Failure      500  {object} httperrors.ErrorResponse
// @Router       /auth/register [post]
func (d *RegisterDeliveryHttpImpl) HandleRegister(w http.ResponseWriter, r *http.Request, req *RegisterRequest) *httperrors.HTTPError {
	challenge, err := d.registerUsecase.Begin(r.Context(), RegisterRequestToModel(req), req.Password)
	if err != nil {
		return registrationError(w, err)
	}
	httpjson.WriteJSON(w, http.StatusAccepted, challenge)
	return nil
}

func (d *RegisterDeliveryHttpImpl) HandleResend(w http.ResponseWriter, r *http.Request, req *ChallengeRequest) *httperrors.HTTPError {
	challenge, err := d.registerUsecase.Resend(r.Context(), req.RegistrationID)
	if err != nil {
		return registrationError(w, err)
	}
	httpjson.WriteJSON(w, http.StatusAccepted, challenge)
	return nil
}

func (d *RegisterDeliveryHttpImpl) HandleVerify(w http.ResponseWriter, r *http.Request, req *VerifyRequest) *httperrors.HTTPError {
	result, err := d.registerUsecase.Verify(r.Context(), req.RegistrationID, req.Code)
	if err != nil {
		return registrationError(w, err)
	}
	cookie.SetSessionCookie(w, r, result.SessionID.String(), models.SessionTTL)
	httpjson.WriteJSON(w, http.StatusCreated, ModelToRegisterResponse(result.User))
	return nil
}

func registrationError(w http.ResponseWriter, err error) *httperrors.HTTPError {
	var codeError *models.RegistrationCodeError
	if errors.As(err, &codeError) && errors.Is(err, models.ErrCodeInvalid) {
		return &httperrors.HTTPError{
			Code:    "CODE_INVALID",
			Message: fmt.Sprintf("Неверный код. Осталось попыток: %d", codeError.Remaining),
			Status:  http.StatusBadRequest,
		}
	}
	var code, message string
	status := http.StatusBadRequest
	switch {
	case errors.Is(err, models.ErrEmailTaken):
		code, message, status = "EMAIL_TAKEN", "Такая электронная почта уже используется", http.StatusConflict
	case errors.Is(err, models.ErrNicknameTaken):
		code, message, status = "NICKNAME_TAKEN", "Этот никнейм уже занят", http.StatusConflict
	case errors.Is(err, models.ErrProfileRequired):
		code, message = "BAD_REQUEST", "Profile is required"
	case errors.Is(err, models.ErrRegistrationNotFound):
		code, message, status = "REGISTRATION_NOT_FOUND", "Регистрация не найдена. Заполните форму заново", http.StatusNotFound
	case errors.Is(err, models.ErrCodeExpired):
		code, message = "CODE_EXPIRED", "Срок действия кода истёк. Запросите новый код"
	case errors.Is(err, models.ErrCodeInvalid):
		code, message = "CODE_INVALID", "Неверный код"
	case errors.Is(err, models.ErrCodeAttempts):
		code, message = "CODE_ATTEMPTS_EXHAUSTED", "Попыток не осталось. Запросите новый код"
	case errors.Is(err, models.ErrResendTooSoon):
		code, message, status = "RESEND_TOO_SOON", "Письмо можно отправлять раз в 5 минут. Попробуйте позже", http.StatusTooManyRequests
		w.Header().Set("Retry-After", "300")
	case errors.Is(err, models.ErrMailUnavailable):
		code, message, status = "MAIL_UNAVAILABLE", "Не удалось отправить письмо. Попробуйте ещё раз", http.StatusServiceUnavailable
	default:
		return httperrors.NewInternalError("Не удалось завершить регистрацию", err)
	}
	return &httperrors.HTTPError{Code: code, Message: message, Status: status}
}
