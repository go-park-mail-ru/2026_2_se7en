package chat

import (
	"net/http"

	"github.com/go-park-mail-ru/2026_2_se7en/internal/infrastructure/http/httperrors"
	httpjson "github.com/go-park-mail-ru/2026_2_se7en/internal/infrastructure/http/json"
	"github.com/go-park-mail-ru/2026_2_se7en/internal/infrastructure/http/middleware"
	"github.com/go-park-mail-ru/2026_2_se7en/internal/infrastructure/http/observability/logger"
	"github.com/go-park-mail-ru/2026_2_se7en/internal/messenger/models"
)

type CreateChannelRequest struct {
	Name        string  `json:"name"`
	Description *string `json:"description,omitempty"`
}

func (r *CreateChannelRequest) IsValid() []httperrors.ErrorDetail {
	fields := CreateGroupRequest{Name: r.Name, Description: r.Description}
	return fields.IsValid()
}

// HandleCreateChannel godoc
// @Summary      Создать приватный канал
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

	detail, err := d.chatUsecase.CreateChannel(r.Context(), userID, req.Name, req.Description)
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
