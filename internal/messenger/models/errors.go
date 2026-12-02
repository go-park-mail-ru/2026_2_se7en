package models

import "errors"

var (
	ErrUserNotFound              = errors.New("user not found")
	ErrChatNotFound              = errors.New("chat not found")
	ErrChatMemberNotFound        = errors.New("chat member not found")
	ErrChatPermissionDenied      = errors.New("chat permission denied")
	ErrInvalidChatOperation      = errors.New("invalid chat operation")
	ErrChatMemberExists          = errors.New("chat member already exists")
	ErrChatMemberLimit           = errors.New("chat member limit reached")
	ErrMessageNotFound           = errors.New("message not found")
	ErrMessageContentInvalid     = errors.New("message content is invalid")
	ErrSessionNotFound           = errors.New("session not found")
	ErrSessionServiceUnavailable = errors.New("session service unavailable")
	ErrSessionCheckTimeout       = errors.New("session check timeout")
)
