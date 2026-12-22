package chat

import (
	"context"
	"net/http"

	"github.com/go-park-mail-ru/2026_2_se7en/internal/infrastructure/http/httperrors"
	httpjson "github.com/go-park-mail-ru/2026_2_se7en/internal/infrastructure/http/json"
	"github.com/go-park-mail-ru/2026_2_se7en/internal/infrastructure/http/middleware"
	"github.com/go-park-mail-ru/2026_2_se7en/internal/infrastructure/http/observability/logger"
	"github.com/go-park-mail-ru/2026_2_se7en/internal/messenger/models"
	"github.com/google/uuid"
)

//easyjson:json
type CreateChannelRequest struct {
	IsPublic        bool    `json:"is_public"`
	CommentsEnabled *bool   `json:"comments_enabled,omitempty"`
	Name            string  `json:"name"`
	Description     *string `json:"description,omitempty"`
}

func (r *CreateChannelRequest) IsValid() []httperrors.ErrorDetail {
	fields := CreateGroupRequest{Name: r.Name, Description: r.Description}
	return fields.IsValid()
}

//easyjson:json
type AdvanceChannelReadRequest struct {
	MessageID uuid.UUID `json:"message_id" format:"uuid"`
}

func (r *AdvanceChannelReadRequest) IsValid() []httperrors.ErrorDetail {
	if r.MessageID == uuid.Nil {
		return []httperrors.ErrorDetail{{Field: "message_id", Reason: "Invalid message_id"}}
	}
	return nil
}

// HandleCreateChannel godoc
// @Summary      Создать канал
// @Tags         chats
// @Accept       json
// @Produce      json
// @Security     SessionCookie
// @Param        request body CreateChannelRequest true "Данные канала"
// @Success      201 {object} ChatDetailResponse
// @Failure      400 {object} httperrors.ErrorResponse
// @Failure      401 {object} httperrors.ErrorResponse
// @Failure      500 {object} httperrors.ErrorResponse
// @Router       /chats/channels [post]
func (d *ChatDeliveryHttpImpl) HandleCreateChannel(w http.ResponseWriter, r *http.Request, req *CreateChannelRequest) *httperrors.HTTPError {
	userID, ok := middleware.UserIDFromContext(r.Context())
	if !ok {
		return httperrors.NewUnauthorized("Authorization required")
	}

	commentsEnabled := true
	if req.CommentsEnabled != nil {
		commentsEnabled = *req.CommentsEnabled
	}
	detail, err := d.chatUsecase.CreateChannel(r.Context(), userID, req.Name, req.Description, req.IsPublic, commentsEnabled)
	if err != nil {
		d.log.ErrorContext(r.Context(), "Create channel failed", logger.Error(err))
		return mapChatError(err)
	}

	d.broadcaster.BroadcastToUser(userID, models.Event{
		Type:    models.EventChatCreated,
		Payload: map[string]any{"chat_id": detail.Chat.ID},
	})
	httpjson.WriteJSON(w, http.StatusCreated, ChatDetailToResponse(detail))
	return nil
}

// HandleAdvanceChannelRead godoc
// @Summary      Обновить личную позицию чтения канала
// @Tags         chats
// @Accept       json
// @Security     SessionCookie
// @Param        id path string true "ID канала" format(uuid)
// @Param        request body AdvanceChannelReadRequest true "Последний прочитанный пост"
// @Success      204
// @Failure      400 {object} httperrors.ErrorResponse
// @Failure      401 {object} httperrors.ErrorResponse
// @Failure      404 {object} httperrors.ErrorResponse
// @Failure      500 {object} httperrors.ErrorResponse
// @Router       /chats/{id}/read [patch]
func (d *ChatDeliveryHttpImpl) HandleAdvanceChannelRead(w http.ResponseWriter, r *http.Request, req *AdvanceChannelReadRequest) *httperrors.HTTPError {
	userID, ok := middleware.UserIDFromContext(r.Context())
	if !ok {
		return httperrors.NewUnauthorized("Authorization required")
	}

	chatID, err := uuid.Parse(r.PathValue("id"))
	if err != nil || chatID == uuid.Nil {
		return httperrors.NewBadRequest("Invalid id", nil)
	}

	changed, err := d.chatUsecase.AdvanceChannelRead(r.Context(), userID, chatID, req.MessageID)
	if err != nil {
		d.log.ErrorContext(r.Context(), "Advance channel read failed", logger.Error(err))
		return mapChatError(err)
	}

	if changed {
		d.broadcaster.BroadcastToUser(userID, models.Event{
			Type:    models.EventChatActivity,
			Payload: ChatActivityPayload{ChatID: chatID},
		})
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// @Summary Просмотреть публичный канал
// @Tags chats
// @Security SessionCookie
// @Param id path string true "ID канала" format(uuid)
// @Success 200 {object} ChatDetailResponse
// @Failure 404 {object} httperrors.ErrorResponse
// @Router /chats/{id}/preview [get]
func (d *ChatDeliveryHttpImpl) HandlePreviewChannel(w http.ResponseWriter, r *http.Request) {
	d.publicChannelResponse(w, r, d.chatUsecase.PreviewChannel)
}

// @Summary Подписаться на публичный канал
// @Tags chats
// @Security SessionCookie
// @Param id path string true "ID канала" format(uuid)
// @Success 200 {object} ChatDetailResponse
// @Failure 404 {object} httperrors.ErrorResponse
// @Router /chats/{id}/subscribe [post]
func (d *ChatDeliveryHttpImpl) HandleSubscribeChannel(w http.ResponseWriter, r *http.Request) {
	d.publicChannelResponse(w, r, d.chatUsecase.SubscribeChannel)
}

func (d *ChatDeliveryHttpImpl) publicChannelResponse(w http.ResponseWriter, r *http.Request, action func(context.Context, uuid.UUID, uuid.UUID) (*models.ChatDetail, error)) {
	user, ok := middleware.UserIDFromContext(r.Context())
	if !ok {
		httperrors.WriteError(w, httperrors.NewUnauthorized("Authorization required"))
		return
	}
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil || id == uuid.Nil {
		httperrors.WriteError(w, httperrors.NewBadRequest("Invalid id", nil))
		return
	}
	detail, err := action(r.Context(), user, id)
	if err != nil {
		httperrors.WriteError(w, mapChatError(err))
		return
	}
	httpjson.WriteJSON(w, http.StatusOK, ChatDetailToResponse(detail))
}
