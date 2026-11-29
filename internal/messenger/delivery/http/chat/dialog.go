package chat

import (
	"github.com/go-park-mail-ru/2026_2_se7en/internal/infrastructure/http/httperrors"
	"net/http"

	httpjson "github.com/go-park-mail-ru/2026_2_se7en/internal/infrastructure/http/json"
	"github.com/go-park-mail-ru/2026_2_se7en/internal/infrastructure/http/middleware"
	"github.com/go-park-mail-ru/2026_2_se7en/internal/infrastructure/http/observability/logger"
	"github.com/go-park-mail-ru/2026_2_se7en/internal/messenger/models"
	"github.com/google/uuid"
)

// HandleCreateDialog godoc
// @Summary      Получить или создать диалог
// @Description  Возвращает существующий диалог с пользователем или создаёт новый
// @Tags         chats
// @Accept       json
// @Produce      json
// @Security     SessionCookie
// @Param        request body CreateDialogRequest true "Данные для создания"
// @Success      200 {object} ChatDetailResponse
// @Failure      400 {object} httperrors.ErrorResponse
// @Failure      401 {object} httperrors.ErrorResponse
// @Failure      404 {object} httperrors.ErrorResponse
// @Failure      500 {object} httperrors.ErrorResponse
// @Router       /chats/dialogs [post]
func (d *ChatDeliveryHttpImpl) HandleCreateDialog(w http.ResponseWriter, r *http.Request, req *CreateDialogRequest) *httperrors.HTTPError {

	userID, ok := middleware.UserIDFromContext(r.Context())
	if !ok {
		return httperrors.NewUnauthorized("Authorization required")
	}

	if userID == req.PeerID {
		return httperrors.NewBadRequest("Validation failed", []httperrors.ErrorDetail{{Field: "peer_id", Reason: "Cannot create a dialog with yourself"}})
	}

	result, status, err := d.chatUsecase.CreateDialog(r.Context(), userID, req.PeerID)
	if err != nil {
		d.log.ErrorContext(r.Context(), "HandleCreateDialog failed", logger.Error(err))

		return mapChatError(err)
	}
	result.IsOnline = d.chatOnline(result.Chat, result.PeerID)

	if status == models.DialogCreated || status == models.DialogRestored {
		event := models.Event{
			Type:    models.EventChatCreated,
			Payload: map[string]any{"chat_id": result.Chat.ID},
		}

		d.broadcaster.BroadcastToUser(userID, event)
		if status == models.DialogCreated {
			d.broadcaster.BroadcastToUser(req.PeerID, event)
		}
	}

	httpjson.WriteJSON(w, http.StatusOK, ChatDetailToResponse(result))
	return nil
}

// HandleHideDialog godoc
// @Summary      Скрыть диалог
// @Description  Убирает текущего пользователя из диалога
// @Tags         chats
// @Security     SessionCookie
// @Param        id path string true "ID диалога (UUID)" format(uuid)
// @Success      204 "Диалог скрыт"
// @Failure      400 {object} httperrors.ErrorResponse
// @Failure      401 {object} httperrors.ErrorResponse
// @Failure      404 {object} httperrors.ErrorResponse
// @Failure      500 {object} httperrors.ErrorResponse
// @Router       /chats/{id}/hide [post]
func (d *ChatDeliveryHttpImpl) HandleHideDialog(w http.ResponseWriter, r *http.Request) {
	userID, ok := middleware.UserIDFromContext(r.Context())
	if !ok {
		httperrors.WriteError(w, httperrors.NewUnauthorized("Authorization required"))
		return
	}

	chatID, err := uuid.Parse(r.PathValue("id"))
	if err != nil || chatID == uuid.Nil {
		if err != nil {
			d.log.ErrorContext(r.Context(), "HandleHideDialog failed", logger.Error(err))
		}

		httperrors.WriteError(w, httperrors.NewBadRequest("Invalid id", []httperrors.ErrorDetail{{Field: "id", Reason: "id must be a valid UUID"}}))
		return
	}

	if err := d.chatUsecase.HideDialog(r.Context(), userID, chatID); err != nil {
		d.log.ErrorContext(r.Context(), "HandleHideDialog failed", logger.Error(err))

		httperrors.WriteError(w, mapChatError(err))
		return
	}

	d.broadcaster.RevokeUserFromChat(userID, chatID)
	d.broadcaster.BroadcastToUser(userID, models.Event{Type: models.EventUnsubscribed, Payload: map[string]any{"chat_id": chatID}})
	d.broadcaster.BroadcastToUsers([]uuid.UUID{userID}, models.Event{
		Type:    models.EventChatActivity,
		Payload: ChatActivityPayload{ChatID: chatID},
	})

	w.WriteHeader(http.StatusNoContent)
}
