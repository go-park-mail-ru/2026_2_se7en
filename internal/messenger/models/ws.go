package models

import "github.com/google/uuid"

const (
	EventSubscribed          = "subscribed"
	EventUnsubscribed        = "unsubscribed"
	EventChatCreated         = "chat.created"
	EventChatUpdated         = "chat.updated"
	EventChatActivity        = "chat.activity"
	EventChatDeleted         = "chat.deleted"
	EventMemberAdded         = "member.added"
	EventMemberUpdated       = "member.updated"
	EventMemberRemoved       = "member.deleted"
	EventTypingStarted       = "typing.started"
	EventTypingStopped       = "typing.stopped"
	EventMessageCreated      = "message.created"
	EventMessageRead         = "message.read"
	EventMessageViewsUpdated = "message.views_updated"
	EventMessageUpdated      = "message.updated"
	EventMessageDeleted      = "message.deleted"

	ActionSubscribe       = "subscribe"
	ActionUnsubscribe     = "unsubscribe"
	ActionTypingStart     = "typing.start"
	ActionTypingStop      = "typing.stop"
	ActionMessageMarkRead = "message.mark_read"
)

//easyjson:json
type Event struct {
	Type    string `json:"type"`
	Payload any    `json:"payload,omitempty"`
}

//easyjson:json
type Action struct {
	Type      string    `json:"type"`
	ChatID    uuid.UUID `json:"chat_id,omitempty"`
	MessageID uuid.UUID `json:"message_id,omitempty"`
}
