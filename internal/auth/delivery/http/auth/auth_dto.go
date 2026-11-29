package auth

import "github.com/google/uuid"

type LoginRequest struct {
	Email    string `json:"email" format:"email" binding:"required"`
	Password string `json:"password" binding:"required"`
}

type UpdatePasswordRequest struct {
	OldPassword string `json:"old_password" binding:"required"`
	NewPassword string `json:"new_password" binding:"required"`
}

type UserResponse struct {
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
