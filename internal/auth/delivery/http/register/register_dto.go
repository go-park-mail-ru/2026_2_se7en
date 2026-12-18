package register

import "github.com/google/uuid"

type RegisterRequest struct {
	Email       string  `json:"email" format:"email" binding:"required"`
	Password    string  `json:"password" binding:"required"`
	PhoneNumber *string `json:"phone_number,omitempty"`
	Nickname    string  `json:"nickname" binding:"required"`
	FirstName   string  `json:"first_name" binding:"required"`
	LastName    *string `json:"last_name,omitempty"`
}

type RegisterResponse struct {
	ID          uuid.UUID       `json:"id" format:"uuid"`
	Email       string          `json:"email" format:"email"`
	PhoneNumber *string         `json:"phone_number,omitempty"`
	Profile     ProfileResponse `json:"profile"`
}

type ProfileResponse struct {
	ID        uuid.UUID  `json:"id" format:"uuid"`
	Nickname  string     `json:"nickname"`
	FirstName string     `json:"first_name"`
	LastName  *string    `json:"last_name,omitempty"`
	Bio       *string    `json:"bio,omitempty"`
	IconID    *uuid.UUID `json:"icon_id,omitempty" format:"uuid"`
}

type ChallengeRequest struct {
	RegistrationID uuid.UUID `json:"registration_id"`
}
type VerifyRequest struct {
	RegistrationID uuid.UUID `json:"registration_id"`
	Code           string    `json:"code"`
}
