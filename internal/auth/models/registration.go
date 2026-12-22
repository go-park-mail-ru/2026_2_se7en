package models

import (
	"errors"
	"github.com/google/uuid"
	"time"
)

const RegistrationCodeTTL = 10 * time.Minute
const RegistrationResendInterval = 5 * time.Minute
const RegistrationMaxAttempts = 5

var (
	ErrRegistrationNotFound = errors.New("registration not found")
	ErrCodeExpired          = errors.New("registration code expired")
	ErrCodeInvalid          = errors.New("invalid registration code")
	ErrCodeAttempts         = errors.New("registration code attempts exhausted")
	ErrResendTooSoon        = errors.New("registration resend too soon")
	ErrMailUnavailable      = errors.New("registration mail unavailable")
)

type RegistrationCodeError struct {
	Remaining int
}

func (e *RegistrationCodeError) Error() string { return e.Unwrap().Error() }

func (e *RegistrationCodeError) Unwrap() error {
	if e.Remaining == 0 {
		return ErrCodeAttempts
	}
	return ErrCodeInvalid
}

type PendingRegistration struct {
	ID           uuid.UUID
	User         *User
	PasswordHash string
	CodeHash     string
	ExpiresAt    time.Time
	ResendAt     time.Time
	Attempts     int
	SendID       uuid.UUID
	SendUntil    time.Time
}

//easyjson:json
type RegistrationChallenge struct {
	RegistrationID uuid.UUID `json:"registration_id"`
	Email          string    `json:"email"`
	ExpiresAt      time.Time `json:"expires_at"`
	ResendAt       time.Time `json:"resend_at"`
}

func (p *PendingRegistration) Challenge() *RegistrationChallenge {
	return &RegistrationChallenge{RegistrationID: p.ID, Email: p.User.Email, ExpiresAt: p.ExpiresAt, ResendAt: p.ResendAt}
}
