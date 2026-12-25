package chat

import (
	"encoding/json"
	"net/http"

	"github.com/go-park-mail-ru/2026_2_se7en/internal/infrastructure/http/httperrors"
	"github.com/google/uuid"
)

func (d *ChatDeliveryHttpImpl) HandleVoiceTranscription(w http.ResponseWriter, r *http.Request) {
	user, chat, ok := attachmentActor(w, r)
	if !ok {
		return
	}
	id, err := uuid.Parse(r.PathValue("attachment_id"))
	if err != nil || id == uuid.Nil {
		httperrors.WriteError(w, httperrors.NewBadRequest("Invalid attachment ID", nil))
		return
	}
	file, err := d.attachments.GetVisibleAttachment(r.Context(), user, chat, id)
	if err != nil {
		attachmentError(w, err)
		return
	}
	if file.Kind != "voice" {
		httperrors.WriteError(w, httperrors.NewBadRequest("Вложение не является голосовым сообщением", nil))
		return
	}
	result, err := d.attachmentFiles.VoiceTranscription(r.Context(), file.ID, r.Method == http.MethodPost)
	if err != nil {
		attachmentError(w, err)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "private, no-store")
	_ = json.NewEncoder(w).Encode(result)
}
