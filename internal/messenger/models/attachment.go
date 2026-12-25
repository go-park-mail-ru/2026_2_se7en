package models

import (
	"fmt"
	"time"

	"github.com/google/uuid"
)

//easyjson:json
type Attachment struct {
	ID          uuid.UUID  `json:"id"`
	Kind        string     `json:"kind"`
	Name        string     `json:"name"`
	MIMEType    string     `json:"mime_type"`
	SizeBytes   int64      `json:"size_bytes"`
	Width       int32      `json:"width,omitempty"`
	Height      int32      `json:"height,omitempty"`
	DurationMS  int64      `json:"duration_ms,omitempty"`
	PreviewSize int64      `json:"-"`
	URL         string     `json:"url,omitempty"`
	PreviewURL  string     `json:"preview_url,omitempty"`
	MessageID   *uuid.UUID `json:"message_id,omitempty"`
	CreatedAt   *time.Time `json:"created_at,omitempty"`
}

func (a *Attachment) SetURLs(chatID uuid.UUID) {
	a.URL = fmt.Sprintf("/api/v1/chats/%s/attachments/%s", chatID, a.ID)
	if a.Kind == "image" || a.Kind == "video" {
		a.PreviewURL = a.URL + "/preview"
	}
}

//easyjson:json
type AttachmentSubmission struct {
	ClientID uuid.UUID
	Uploads  []uuid.UUID
	Content  *string
	ReplyID  *uuid.UUID
}

//easyjson:json
type AttachmentStoredPreview struct {
	PreviewSize int64 `json:"preview_size"`
}

type VoiceTranscription struct {
	State string `json:"state"`
	Text  string `json:"text,omitempty"`
}
