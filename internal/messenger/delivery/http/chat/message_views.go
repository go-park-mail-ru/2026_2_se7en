package chat

import (
	"net/http"

	"github.com/go-park-mail-ru/2026_2_se7en/internal/infrastructure/http/httperrors"
	httpjson "github.com/go-park-mail-ru/2026_2_se7en/internal/infrastructure/http/json"
	"github.com/go-park-mail-ru/2026_2_se7en/internal/infrastructure/http/middleware"
	"github.com/go-park-mail-ru/2026_2_se7en/internal/infrastructure/http/observability/logger"
	"github.com/go-park-mail-ru/2026_2_se7en/internal/messenger/models"
	"github.com/google/uuid"
)

//easyjson:json
type RecordMessageViewsRequest struct {
	MessageIDs []uuid.UUID `json:"message_ids"`
}

func (r *RecordMessageViewsRequest) IsValid() []httperrors.ErrorDetail {
	if len(r.MessageIDs) == 0 || len(r.MessageIDs) > 50 {
		return []httperrors.ErrorDetail{{Field: "message_ids", Reason: "Provide between 1 and 50 message IDs"}}
	}
	for _, id := range r.MessageIDs {
		if id == uuid.Nil {
			return []httperrors.ErrorDetail{{Field: "message_ids", Reason: "Every message ID must be a valid UUID"}}
		}
	}
	return nil
}

//easyjson:json
type MessageViewCountResponse struct {
	MessageID  uuid.UUID `json:"message_id"`
	ViewsCount int       `json:"views_count"`
}

//easyjson:json
type RecordMessageViewsResponse struct {
	Items []MessageViewCountResponse `json:"items"`
}

func (d *ChatDeliveryHttpImpl) HandleRecordMessageViews(w http.ResponseWriter, r *http.Request, req *RecordMessageViewsRequest) *httperrors.HTTPError {
	userID, ok := middleware.UserIDFromContext(r.Context())
	if !ok {
		return httperrors.NewUnauthorized("Authorization required")
	}
	chatID, err := uuid.Parse(r.PathValue("id"))
	if err != nil || chatID == uuid.Nil {
		return httperrors.NewBadRequest("Invalid id", nil)
	}
	counts, err := d.chatUsecase.RecordMessageViews(r.Context(), userID, chatID, req.MessageIDs)
	if err != nil {
		d.log.ErrorContext(r.Context(), "Record message views failed", logger.Error(err))
		return mapChatError(err)
	}
	response := RecordMessageViewsResponse{Items: make([]MessageViewCountResponse, 0, len(counts))}
	for _, count := range counts {
		response.Items = append(response.Items, MessageViewCountResponse{MessageID: count.MessageID, ViewsCount: count.ViewsCount})
		if count.Changed {
			d.broadcaster.BroadcastToChat(chatID, models.Event{
				Type:    models.EventMessageViewsUpdated,
				Payload: map[string]any{"chat_id": chatID, "message_id": count.MessageID, "views_count": count.ViewsCount},
			})
		}
	}
	httpjson.WriteJSON(w, http.StatusOK, response)
	return nil
}
