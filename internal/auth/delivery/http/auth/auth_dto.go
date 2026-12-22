package auth

import "github.com/google/uuid"

//easyjson:json
type LoginRequest struct {
	Email    string `json:"email" format:"email" binding:"required"`
	Password string `json:"password" binding:"required"`
}

//easyjson:json
type UpdatePasswordRequest struct {
	OldPassword string `json:"old_password" binding:"required"`
	NewPassword string `json:"new_password" binding:"required"`
}

//easyjson:json
type UserResponse struct {
	ID          uuid.UUID       `json:"id" format:"uuid"`
	Email       string          `json:"email" format:"email"`
	PhoneNumber *string         `json:"phone_number,omitempty"`
	Profile     ProfileResponse `json:"profile"`
}

//easyjson:json
type ProfileResponse struct {
	ID        uuid.UUID  `json:"id" format:"uuid"`
	Nickname  string     `json:"nickname"`
	FirstName string     `json:"first_name"`
	LastName  *string    `json:"last_name,omitempty"`
	Bio       *string    `json:"bio,omitempty"`
	IconID    *uuid.UUID `json:"icon_id,omitempty" format:"uuid"`
}
