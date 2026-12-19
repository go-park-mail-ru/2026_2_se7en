package chat

import (
	"context"
	"errors"
	chatrepo "github.com/go-park-mail-ru/2026_2_se7en/internal/messenger/repository/chat"
	"log/slog"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"github.com/go-park-mail-ru/2026_2_se7en/internal/infrastructure/http/httperrors"
	httpjson "github.com/go-park-mail-ru/2026_2_se7en/internal/infrastructure/http/json"
	"github.com/go-park-mail-ru/2026_2_se7en/internal/infrastructure/http/middleware"
	"github.com/go-park-mail-ru/2026_2_se7en/internal/infrastructure/http/observability/logger"
	"github.com/go-park-mail-ru/2026_2_se7en/internal/messenger/models"
	"github.com/google/uuid"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

var (
	errInvalidChatLimit = errors.New("invalid chat limit")
	errInvalidChatType  = errors.New("invalid chat type")
)

type Broadcaster interface {
	IsOnline(userID uuid.UUID) bool
	BroadcastToChat(chatID uuid.UUID, event models.Event)
	BroadcastToUser(userID uuid.UUID, event models.Event)
	BroadcastToUsers(userIDs []uuid.UUID, event models.Event)
	RevokeUserFromChat(userID, chatID uuid.UUID)
	RemoveChat(chatID uuid.UUID)
}

type ChatDeliveryHttpImpl struct {
	attachments     *chatrepo.ChatRepositoryImpl
	attachmentFiles AttachmentFiles
	log             *slog.Logger

	chatUsecase ChatUsecase
	broadcaster Broadcaster
}

func NewChatDeliveryHttpImpl(chatUsecase ChatUsecase, broadcaster Broadcaster, baseLog *slog.Logger) *ChatDeliveryHttpImpl {
	return &ChatDeliveryHttpImpl{
		log:         logger.Scope(baseLog, logger.LayerDelivery, logger.ModuleChat),
		chatUsecase: chatUsecase, broadcaster: broadcaster}
}

// HandleGetListUserChats godoc
// @Summary      Список чатов пользователя
// @Description  Возвращает страницу чатов с фильтрацией по типу
// @Tags         chats
// @Produce      json
// @Security     SessionCookie
// @Param        limit  query    int     false  "Размер списка (1-50)"  default(20)
// @Param        type   query    string  false  "Фильтр по типу чата"    Enums(dialog, group, channel)
// @Param        after_time query string false "Время активности последнего чата (RFC3339Nano)"
// @Param        after_id   query string false "ID последнего чата"
// @Success      200  {object} ListChatsResponse
// @Failure 400 {object} httperrors.ErrorResponse
// @Failure 401 {object} httperrors.ErrorResponse
// @Failure 409 {object} httperrors.ErrorResponse
// @Failure 500 {object} httperrors.ErrorResponse
// @Router       /chats [get]
func (d *ChatDeliveryHttpImpl) HandleGetListUserChats(w http.ResponseWriter, r *http.Request) {
	userID, ok := middleware.UserIDFromContext(r.Context())
	if !ok {
		httperrors.WriteError(w, httperrors.NewUnauthorized("Authorization required"))
		return
	}

	q := r.URL.Query()

	limit, err := parseQueryInt(q, "limit")
	if err != nil {
		d.log.ErrorContext(r.Context(), "HandleGetListUserChats failed", logger.Error(err))

		httperrors.WriteError(w, httperrors.NewBadRequest("Invalid limit format", []httperrors.ErrorDetail{{Field: "limit", Reason: err.Error()}}))
		return
	}

	if _, present := q["limit"]; !present {
		limit = 20
	}

	if limit < 1 || limit > 50 {
		httperrors.WriteError(w, httperrors.NewBadRequest("Invalid limit", []httperrors.ErrorDetail{{Field: "limit", Reason: "Limit must be between 1 and 50"}}))
		return
	}

	chatType := ""
	if vals, present := q["type"]; present {
		if len(vals) != 1 || vals[0] == "" {
			httperrors.WriteError(w, httperrors.NewBadRequest("Invalid type format", []httperrors.ErrorDetail{{Field: "type", Reason: "Type must be a single non-empty value"}}))
			return
		}

		chatType = vals[0]
	}

	if chatType != "" && chatType != "dialog" && chatType != "group" && chatType != "channel" {
		httperrors.WriteError(w, httperrors.NewBadRequest("Invalid type", []httperrors.ErrorDetail{{Field: "type", Reason: "Invalid chat type"}}))
		return
	}

	cursorTime, cursorID, err := parseChatPagination(q)
	if err != nil {
		httperrors.WriteError(w, httperrors.NewBadRequest("Invalid pagination boundary", nil))
		return
	}

	search, ok := parseSearch(w, q.Get("q"))
	if !ok {
		return
	}
	items, err := d.chatUsecase.GetListUserChats(r.Context(), userID, limit+1, chatType, cursorTime, cursorID, search)
	if err != nil {
		d.log.ErrorContext(r.Context(), "HandleGetListUserChats failed", logger.Error(err))

		httperrors.WriteError(w, mapChatError(err))
		return
	}
	for _, item := range items {
		if item != nil {
			item.IsOnline = d.chatOnline(item.Chat, item.PeerID)
		}
	}

	hasMore := len(items) > limit
	if hasMore {
		items = items[:limit]
	}

	response := ChatItemsToResponse(items)
	if hasMore && len(items) > 0 && items[len(items)-1] != nil && items[len(items)-1].Chat != nil {
		nextTime := items[len(items)-1].ActivityAt.UTC()
		nextID := items[len(items)-1].Chat.ID
		response.NextAfterTime = &nextTime
		response.NextAfterID = &nextID
	}

	httpjson.WriteJSON(w, http.StatusOK, response)
}

// HandleGetChatDetail godoc
// @Summary      Детали чата для пользователя
// @Description  Возвращает чат и роль текущего пользователя в нём
// @Tags         chats
// @Produce      json
// @Security     SessionCookie
// @Param        id path string true "ID чата (UUID)" format(uuid)
// @Success      200  {object} ChatDetailResponse
// @Failure 400 {object} httperrors.ErrorResponse
// @Failure 401 {object} httperrors.ErrorResponse
// @Failure 404 {object} httperrors.ErrorResponse
// @Failure 500 {object} httperrors.ErrorResponse
// @Router       /chats/{id} [get]
func (d *ChatDeliveryHttpImpl) HandleGetChatDetail(w http.ResponseWriter, r *http.Request) {
	userID, ok := middleware.UserIDFromContext(r.Context())
	if !ok {
		httperrors.WriteError(w, httperrors.NewUnauthorized("Authorization required"))
		return
	}

	chatID, err := uuid.Parse(r.PathValue("id"))
	if err != nil || chatID == uuid.Nil {
		if err != nil {
			d.log.ErrorContext(r.Context(), "HandleGetChatDetail failed", logger.Error(err))
		}

		httperrors.WriteError(w, httperrors.NewBadRequest("Invalid id", []httperrors.ErrorDetail{{Field: "id", Reason: "id must be a valid UUID"}}))
		return
	}

	result, err := d.chatUsecase.GetChatDetail(r.Context(), userID, chatID)
	if err != nil {
		d.log.ErrorContext(r.Context(), "HandleGetChatDetail failed", logger.Error(err))

		httperrors.WriteError(w, mapChatError(err))
		return
	}
	result.IsOnline = d.chatOnline(result.Chat, result.PeerID)

	httpjson.WriteJSON(w, http.StatusOK, ChatDetailToResponse(result))
}

func (r *SetChatMuteRequest) IsValid() []httperrors.ErrorDetail {
	if r.IsMuted == nil {
		return []httperrors.ErrorDetail{{Field: "is_muted", Reason: "is_muted is required"}}
	}
	return nil
}

func (d *ChatDeliveryHttpImpl) HandleSetChatMute(w http.ResponseWriter, r *http.Request, req *SetChatMuteRequest) *httperrors.HTTPError {
	userID, ok := middleware.UserIDFromContext(r.Context())
	if !ok {
		return httperrors.NewUnauthorized("Authorization required")
	}

	chatID, err := uuid.Parse(r.PathValue("id"))
	if err != nil || chatID == uuid.Nil {
		return httperrors.NewBadRequest("Invalid id", []httperrors.ErrorDetail{{Field: "id", Reason: "id must be a valid UUID"}})
	}
	if err := d.chatUsecase.SetChatMuted(r.Context(), userID, chatID, *req.IsMuted); err != nil {
		return mapChatError(err)
	}

	response := ChatMuteResponse{ChatID: chatID, IsMuted: *req.IsMuted}
	d.broadcaster.BroadcastToUser(userID, models.Event{Type: models.EventChatUpdated, Payload: response})
	httpjson.WriteJSON(w, http.StatusOK, response)
	return nil
}

// HandleDeleteChat godoc
// @Summary      Удалить чат
// @Description  Удаляет диалог для обоих участников или группу для её создателя
// @Tags         chats
// @Security     SessionCookie
// @Param        id path string true "ID чата (UUID)" format(uuid)
// @Success      204 "Чат удалён"
// @Failure      400 {object} httperrors.ErrorResponse
// @Failure      401 {object} httperrors.ErrorResponse
// @Failure      403 {object} httperrors.ErrorResponse
// @Failure      404 {object} httperrors.ErrorResponse
// @Failure      500 {object} httperrors.ErrorResponse
// @Router       /chats/{id} [delete]
func (d *ChatDeliveryHttpImpl) HandleDeleteChat(w http.ResponseWriter, r *http.Request) {
	userID, ok := middleware.UserIDFromContext(r.Context())
	if !ok {
		httperrors.WriteError(w, httperrors.NewUnauthorized("Authorization required"))
		return
	}

	chatID, err := uuid.Parse(r.PathValue("id"))
	if err != nil || chatID == uuid.Nil {
		if err != nil {
			d.log.ErrorContext(r.Context(), "HandleDeleteChat failed", logger.Error(err))
		}

		httperrors.WriteError(w, httperrors.NewBadRequest("Invalid id", []httperrors.ErrorDetail{{Field: "id", Reason: "id must be a valid UUID"}}))
		return
	}

	userIDs, err := d.chatUsecase.GetActiveMemberIDs(r.Context(), chatID)
	if err != nil {
		httperrors.WriteError(w, mapChatError(err))
		return
	}

	if err := d.chatUsecase.DeleteChat(r.Context(), userID, chatID); err != nil {
		d.log.ErrorContext(r.Context(), "HandleDeleteChat failed", logger.Error(err))

		httperrors.WriteError(w, mapChatError(err))
		return
	}

	d.broadcaster.RemoveChat(chatID)
	d.broadcaster.BroadcastToUsers(userIDs, models.Event{Type: models.EventChatDeleted, Payload: map[string]any{"chat_id": chatID}})

	w.WriteHeader(http.StatusNoContent)
}

func parseQueryInt(query url.Values, key string) (int, error) {
	vals, present := query[key]
	if !present {
		return 0, nil
	}

	if len(vals) != 1 {
		return 0, errInvalidChatLimit
	}

	val, err := strconv.Atoi(vals[0])
	if err != nil {

		return 0, err
	}

	return val, nil
}

func parseQueryUUID(query url.Values, key string) (uuid.UUID, error) {
	vals, present := query[key]
	if !present {
		return uuid.Nil, nil
	}

	if len(vals) != 1 {
		return uuid.Nil, errors.New("invalid UUID")
	}

	val, err := uuid.Parse(vals[0])
	if err != nil || val == uuid.Nil {

		return uuid.Nil, errors.New("invalid UUID")
	}

	return val, nil
}

func parseChatPagination(q url.Values) (*time.Time, uuid.UUID, error) {
	timeValues, hasTime := q["after_time"]
	idValues, hasID := q["after_id"]
	if !hasTime && !hasID {
		return nil, uuid.Nil, nil
	}
	if !hasTime || !hasID || len(timeValues) != 1 || len(idValues) != 1 {
		return nil, uuid.Nil, errors.New("invalid pagination boundary")
	}

	parsedTime, err := time.Parse(time.RFC3339Nano, timeValues[0])
	if err != nil {
		return nil, uuid.Nil, err
	}
	parsedID, err := uuid.Parse(idValues[0])
	if err != nil || parsedID == uuid.Nil {
		return nil, uuid.Nil, errors.New("invalid pagination boundary")
	}
	return &parsedTime, parsedID, nil
}

func mapChatError(err error) *httperrors.HTTPError {
	switch {
	case status.Code(err) == codes.Unavailable:
		return httperrors.NewServiceUnavailable("Dependent service is unavailable", err)
	case status.Code(err) == codes.DeadlineExceeded:
		return httperrors.NewGatewayTimeout("Dependent service timed out", err)
	case status.Code(err) == codes.InvalidArgument:
		return httperrors.NewBadRequest("Invalid request", nil)
	case status.Code(err) == codes.NotFound:
		return httperrors.NewNotFound("Resource not found")
	case errors.Is(err, errInvalidChatLimit):
		return httperrors.NewBadRequest("Invalid limit", []httperrors.ErrorDetail{{Field: "limit", Reason: "Limit must be >= 1"}})
	case errors.Is(err, errInvalidChatType):
		return httperrors.NewBadRequest("Invalid type", []httperrors.ErrorDetail{{Field: "type", Reason: "Invalid chat type"}})
	case errors.Is(err, models.ErrChatNotFound), errors.Is(err, models.ErrChatMemberNotFound), errors.Is(err, models.ErrUserNotFound), errors.Is(err, models.ErrMessageNotFound):
		return httperrors.NewNotFound("Resource not found")
	case errors.Is(err, models.ErrChatPermissionDenied):
		return httperrors.NewForbidden("No permissions")
	case errors.Is(err, models.ErrMessageContentInvalid):
		return httperrors.NewBadRequest("Invalid message content", []httperrors.ErrorDetail{{Field: "content", Reason: "Content must not be empty and must not exceed 4096 characters"}})
	case errors.Is(err, models.ErrInvalidChatOperation):
		return httperrors.NewBadRequest("Validation failed", nil)
	case errors.Is(err, models.ErrChatMemberExists):
		return httperrors.NewConflict("Resource already exists", nil)
	case errors.Is(err, models.ErrChatMemberLimit):
		return httperrors.NewConflictWithCode("CHAT_FULL", "Group cannot have more than 100 members", nil)
	default:
		return httperrors.NewInternalError("Something went wrong", err)
	}
}

func (d *ChatDeliveryHttpImpl) broadcastChatActivity(ctx context.Context, chatID uuid.UUID, events ...models.Event) {
	userIDs, err := d.chatUsecase.GetActiveMemberIDs(ctx, chatID)
	if err != nil {
		d.log.ErrorContext(ctx, "Broadcast chat activity failed", logger.Error(err))
		return
	}
	for _, event := range events {
		d.broadcaster.BroadcastToUsers(userIDs, event)
	}
	d.broadcaster.BroadcastToUsers(userIDs, models.Event{
		Type:    models.EventChatActivity,
		Payload: ChatActivityPayload{ChatID: chatID},
	})
}

func (d *ChatDeliveryHttpImpl) broadcastNewMessageActivity(ctx context.Context, chatID, messageID, senderID uuid.UUID) {
	notify, activityOnly, err := d.chatUsecase.GetNewMessageRecipients(ctx, chatID, senderID)
	if err != nil {
		d.log.ErrorContext(ctx, "Get chat notification recipients failed", logger.Error(err))
		d.broadcastChatActivity(ctx, chatID)
		return
	}

	d.broadcaster.BroadcastToUsers(activityOnly, models.Event{
		Type:    models.EventChatActivity,
		Payload: ChatActivityPayload{ChatID: chatID},
	})
	d.broadcaster.BroadcastToUsers(notify, models.Event{
		Type: models.EventChatActivity,
		Payload: ChatActivityPayload{
			ChatID:     chatID,
			NewMessage: &ChatActivityMessage{MessageID: messageID, UserID: senderID},
		},
	})
}

func (d *ChatDeliveryHttpImpl) chatOnline(chat *models.Chat, peerID *uuid.UUID) *bool {
	if chat == nil || chat.Type != "dialog" || peerID == nil {
		return nil
	}

	online := d.broadcaster.IsOnline(*peerID)
	return &online
}
