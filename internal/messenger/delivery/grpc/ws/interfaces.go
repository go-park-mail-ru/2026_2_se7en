package ws

import "github.com/google/uuid"

type Hub interface {
	IsOnline(userID uuid.UUID) bool
	DisconnectSession(sessionID uuid.UUID) uint32
}
