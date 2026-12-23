package chat

import (
	"net/http"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/go-park-mail-ru/2026_2_se7en/internal/infrastructure/http/httperrors"
	httpjson "github.com/go-park-mail-ru/2026_2_se7en/internal/infrastructure/http/json"
	"github.com/go-park-mail-ru/2026_2_se7en/internal/infrastructure/http/middleware"
	"github.com/go-park-mail-ru/2026_2_se7en/internal/infrastructure/http/observability/logger"
	"github.com/go-park-mail-ru/2026_2_se7en/internal/messenger/models"
	"github.com/google/uuid"
)

//easyjson:json
type notificationPreviewResponse struct {
	Title     string  `json:"title"`
	Body      string  `json:"body"`
	AvatarURL *string `json:"avatar_url,omitempty"`
}

func (d *ChatDeliveryHttpImpl) HandleNotificationPreview(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "private, no-store")
	userID, ok := middleware.UserIDFromContext(r.Context())
	if !ok {
		httperrors.WriteError(w, httperrors.NewUnauthorized("Authorization required"))
		return
	}
	chatID, messageID, invalidField := messagePathIDs(r)
	if invalidField != "" {
		httperrors.WriteError(w, httperrors.NewBadRequest("Invalid id", []httperrors.ErrorDetail{{Field: invalidField, Reason: "id must be a valid UUID"}}))
		return
	}
	preview, err := d.chatUsecase.GetNotificationPreview(r.Context(), userID, chatID, messageID)
	if err != nil {
		httperrors.WriteError(w, mapChatError(err))
		return
	}
	httpjson.WriteJSON(w, http.StatusOK, notificationPreviewResponse{Title: preview.Title, Body: preview.Body, AvatarURL: preview.AvatarURL})
}

// HandleGetListMessages godoc
// @Summary      Сообщения чата
// @Description  Возвращает сообщения чата с пагинацией по ID предыдущего сообщения
// @Tags         chats
// @Produce      json
// @Security     SessionCookie
// @Param        id path string true "ID чата (UUID)" format(uuid)
// @Param        limit query int false "Число сообщений (1-50)" default(20)
// @Param        before query string false "ID сообщения для пагинации (UUID)" format(uuid)
// @Success      200 {object} ListMessagesResponse
// @Failure      400 {object} httperrors.ErrorResponse
// @Failure      401 {object} httperrors.ErrorResponse
// @Failure      404 {object} httperrors.ErrorResponse
// @Failure      500 {object} httperrors.ErrorResponse
// @Router       /chats/{id}/messages [get]
func (d *ChatDeliveryHttpImpl) HandleGetListMessages(w http.ResponseWriter, r *http.Request) {
	d.handleMessagePage(w, r, false)
}

func (d *ChatDeliveryHttpImpl) HandleGetMessageComments(w http.ResponseWriter, r *http.Request) {
	userID, ok := middleware.UserIDFromContext(r.Context())
	if !ok {
		httperrors.WriteError(w, httperrors.NewUnauthorized("Authorization required"))
		return
	}
	chatID, postID, invalidField := messagePathIDs(r)
	if invalidField != "" {
		httperrors.WriteError(w, httperrors.NewBadRequest("Invalid id", []httperrors.ErrorDetail{{Field: invalidField, Reason: "id must be a valid UUID"}}))
		return
	}
	limit := 50
	if rawLimit := r.URL.Query().Get("limit"); rawLimit != "" {
		parsed, err := strconv.Atoi(rawLimit)
		if err != nil || parsed < 1 || parsed > 100 {
			httperrors.WriteError(w, httperrors.NewBadRequest("Invalid limit", nil))
			return
		}
		limit = parsed
	}
	var before *uuid.UUID
	if rawBefore := r.URL.Query().Get("before"); rawBefore != "" {
		id, err := uuid.Parse(rawBefore)
		if err != nil || id == uuid.Nil {
			httperrors.WriteError(w, httperrors.NewBadRequest("Invalid before", nil))
			return
		}
		before = &id
	}
	items, err := d.chatUsecase.GetMessageComments(r.Context(), userID, chatID, postID, limit+1, before)
	if err != nil {
		httperrors.WriteError(w, mapChatError(err))
		return
	}
	hasMore := len(items) > limit
	if hasMore {
		items = items[:limit]
	}
	response := MessagesToResponse(items)
	response.HasMore = hasMore
	if len(items) > 0 {
		members, membersErr := d.chatUsecase.GetListMembers(r.Context(), userID, chatID)
		if membersErr != nil {
			d.log.WarnContext(r.Context(), "could not load channel comment authors", logger.Error(membersErr))
		} else {
			profiles := make(map[uuid.UUID]*models.MemberProfile, len(members))
			for i := range members {
				profiles[members[i].UserID] = members[i].Profile
			}
			for i := range response.Items {
				profile := profiles[response.Items[i].UserID]
				if profile == nil {
					continue
				}
				response.Items[i].Author = &MessageAuthorResponse{
					UserID: profile.UserID, Nickname: profile.Nickname, FirstName: profile.FirstName,
					LastName: profile.LastName, IconURL: profile.AvatarURL,
				}
			}
		}
	}
	httpjson.WriteJSON(w, http.StatusOK, response)
}

func (d *ChatDeliveryHttpImpl) HandleSearchMessages(w http.ResponseWriter, r *http.Request) {
	d.handleMessagePage(w, r, true)
}

func (d *ChatDeliveryHttpImpl) handleMessagePage(w http.ResponseWriter, r *http.Request, global bool) {
	userID, ok := middleware.UserIDFromContext(r.Context())
	if !ok {
		httperrors.WriteError(w, httperrors.NewUnauthorized("Authorization required"))
		return
	}

	var chatID *uuid.UUID
	if !global {
		id, err := uuid.Parse(r.PathValue("id"))
		if err != nil || id == uuid.Nil {
			httperrors.WriteError(w, httperrors.NewBadRequest("Invalid id", []httperrors.ErrorDetail{{Field: "id", Reason: "id must be a valid UUID"}}))
			return
		}
		chatID = &id
	}

	q := r.URL.Query()
	search, ok := parseSearch(w, q.Get("q"))
	if !ok {
		return
	}
	if global && search == "" {
		httperrors.WriteError(w, httperrors.NewBadRequest("Search query is required", nil))
		return
	}
	limit := 20
	if _, present := q["limit"]; present {
		parsed, err := parseQueryInt(q, "limit")
		if err != nil {
			d.log.ErrorContext(r.Context(), "HandleGetListMessages failed", logger.Error(err))

			httperrors.WriteError(w, httperrors.NewBadRequest("Invalid limit format", nil))
			return
		}

		limit = parsed
	}

	if limit < 1 || limit > 50 {
		httperrors.WriteError(w, httperrors.NewBadRequest("Validation failed", []httperrors.ErrorDetail{{Field: "limit", Reason: "Limit must be between 1 and 50"}}))
		return
	}

	beforeID, err := parseQueryUUID(q, "before")
	if err != nil {
		d.log.ErrorContext(r.Context(), "HandleGetListMessages failed", logger.Error(err))

		httperrors.WriteError(w, httperrors.NewBadRequest("Invalid before format", nil))
		return
	}

	var before *uuid.UUID
	if _, present := q["before"]; present {
		before = &beforeID
	}

	afterID, err := parseQueryUUID(q, "after")
	if err != nil {
		httperrors.WriteError(w, httperrors.NewBadRequest("Invalid after format", nil))
		return
	}
	unread := q.Get("from_unread")
	if unread != "" && unread != "true" && unread != "false" {
		httperrors.WriteError(w, httperrors.NewBadRequest("Invalid from_unread format", nil))
		return
	}
	fromUnread := unread == "true"
	forward := afterID != uuid.Nil || fromUnread
	if forward && (chatID == nil || search != "" || before != nil || (fromUnread && afterID != uuid.Nil)) {
		httperrors.WriteError(w, httperrors.NewBadRequest("Incompatible message pagination parameters", nil))
		return
	}

	if window, present := q["context"]; present {
		if len(window) != 1 || (window[0] != "true" && window[0] != "false") {
			httperrors.WriteError(w, httperrors.NewBadRequest("Invalid context flag", nil))
			return
		}
		if window[0] == "true" {
			if !fromUnread || global || q.Has("after") || q.Has("before") || search != "" {
				httperrors.WriteError(w, httperrors.NewBadRequest("Context requires an initial unread window", nil))
				return
			}
			page, err := d.chatUsecase.GetInitialMessageWindow(r.Context(), userID, *chatID, limit)
			if err != nil {
				httperrors.WriteError(w, mapChatError(err))
				return
			}
			response := MessagesToResponse(page.Items)
			response.FirstUnreadID = page.FirstUnreadID
			httpjson.WriteJSON(w, http.StatusOK, InitialWindowResponse{ListMessagesResponse: response, ContextIncluded: true, HasMoreOlder: page.HasMoreOlder, HasMoreNewer: page.HasMoreNewer})
			return
		}
	}
	var items []models.Message
	switch {
	case forward:
		var after *uuid.UUID
		if afterID != uuid.Nil {
			after = &afterID
		}
		items, err = d.chatUsecase.GetForwardMessages(r.Context(), userID, *chatID, limit+1, after)
		if err == nil && fromUnread && len(items) == 0 {
			fromUnread = false
			items, err = d.chatUsecase.GetListMessages(r.Context(), userID, *chatID, limit, nil)
		}
	case search != "":
		items, err = d.chatUsecase.SearchMessages(r.Context(), userID, chatID, before, limit, search)
	default:
		items, err = d.chatUsecase.GetListMessages(r.Context(), userID, *chatID, limit, before)
	}
	if err != nil {
		d.log.ErrorContext(r.Context(), "Get message page failed", logger.Error(err))
		httperrors.WriteError(w, mapChatError(err))
		return
	}

	hasMore := len(items) > limit
	if hasMore {
		items = items[:limit]
	}
	response := MessagesToResponse(items)
	response.HasMore = hasMore
	if fromUnread && len(items) > 0 {
		response.FirstUnreadID = &items[0].ID
	}
	httpjson.WriteJSON(w, http.StatusOK, response)
}

func parseSearch(w http.ResponseWriter, value string) (string, bool) {
	value = strings.TrimSpace(value)
	if utf8.RuneCountInString(value) > 200 || strings.ContainsRune(value, 0) {
		httperrors.WriteError(w, httperrors.NewBadRequest("Invalid search query", nil))
		return "", false
	}
	return value, true
}

// HandleCreateMessage godoc
// @Summary      Создать сообщение
// @Description  Отправляет текст или стикер в чат и возвращает созданное сообщение
// @Tags         chats
// @Accept       json
// @Produce      json
// @Security     SessionCookie
// @Param        id path string true "ID чата (UUID)" format(uuid)
// @Param        request body CreateMessageRequest true "Данные сообщения"
// @Success      201 {object} MessageResponse
// @Failure      400 {object} httperrors.ErrorResponse
// @Failure      401 {object} httperrors.ErrorResponse
// @Failure      404 {object} httperrors.ErrorResponse
// @Failure      500 {object} httperrors.ErrorResponse
// @Router       /chats/{id}/messages [post]
func (d *ChatDeliveryHttpImpl) HandleCreateMessage(w http.ResponseWriter, r *http.Request, req *CreateMessageRequest) *httperrors.HTTPError {

	userID, ok := middleware.UserIDFromContext(r.Context())
	if !ok {
		return httperrors.NewUnauthorized("Authorization required")
	}

	chatID, err := uuid.Parse(r.PathValue("id"))
	if err != nil || chatID == uuid.Nil {
		if err != nil {
			d.log.ErrorContext(r.Context(), "HandleCreateMessage failed", logger.Error(err))
		}

		return httperrors.NewBadRequest("Invalid id", []httperrors.ErrorDetail{{Field: "id", Reason: "id must be a valid UUID"}})
	}

	var result *models.Message
	var usecaseErr error
	created := true
	if req.Type == "attachment" {
		result, created, usecaseErr = d.attachments.CreateAttachmentMessage(r.Context(), userID, chatID, models.AttachmentSubmission{
			ClientID: req.ClientMessageID, Uploads: req.UploadIDs, Content: req.Content, ReplyID: req.ReplyToMessageID,
		})
		if usecaseErr != nil {
			attachmentError(w, usecaseErr)
			return nil
		}
	} else {
		result, usecaseErr = d.chatUsecase.CreateMessage(r.Context(), userID, chatID, req.ReplyToMessageID, req.StickerID, req.Content, req.Type)
		if usecaseErr != nil {
			return mapChatError(usecaseErr)
		}
	}

	response := MessageToResponse(*result)
	if !created {
		httpjson.WriteJSON(w, http.StatusCreated, response)
		return nil
	}
	broadcastResponse := response
	if response.ReplyTo != nil {
		broadcastResponse.ReplyTo = &MessageReplyResponse{ID: response.ReplyTo.ID}
	}
	d.broadcaster.BroadcastToChat(chatID, models.Event{
		Type:    models.EventMessageCreated,
		Payload: broadcastResponse,
	})
	d.broadcastNewMessageActivity(r.Context(), chatID, response.ID, userID)

	httpjson.WriteJSON(w, http.StatusCreated, response)
	return nil
}

// HandleUpdateMessage godoc
// @Summary      Редактировать сообщение
// @Description  Изменяет текст сообщения, доступного только его автору
// @Tags         chats
// @Accept       json
// @Produce      json
// @Security     SessionCookie
// @Param        id path string true "ID чата" format(uuid)
// @Param        message_id path string true "ID сообщения" format(uuid)
// @Param        request body UpdateMessageRequest true "Новый текст сообщения"
// @Success      200 {object} MessageResponse
// @Failure      400 {object} httperrors.ErrorResponse
// @Failure      401 {object} httperrors.ErrorResponse
// @Failure      403 {object} httperrors.ErrorResponse
// @Failure      404 {object} httperrors.ErrorResponse
// @Router       /chats/{id}/messages/{message_id} [patch]
func (d *ChatDeliveryHttpImpl) HandleUpdateMessage(w http.ResponseWriter, r *http.Request, req *UpdateMessageRequest) *httperrors.HTTPError {
	userID, ok := middleware.UserIDFromContext(r.Context())
	if !ok {
		return httperrors.NewUnauthorized("Authorization required")
	}

	chatID, messageID, invalidField := messagePathIDs(r)
	if invalidField != "" {
		return httperrors.NewBadRequest("Invalid id", []httperrors.ErrorDetail{{Field: invalidField, Reason: "id must be a valid UUID"}})
	}

	var message *models.Message
	var changed bool
	var err error
	if req.AttachmentCaption {
		message, changed, err = d.attachments.UpdateMessage(r.Context(), userID, chatID, messageID, strings.TrimSpace(req.Content))
	} else {
		message, changed, err = d.chatUsecase.UpdateMessage(r.Context(), userID, chatID, messageID, req.Content)
	}
	if err != nil {
		return mapChatError(err)
	}

	response := MessageToResponse(*message)
	if changed {
		d.broadcaster.BroadcastToChat(chatID, models.Event{
			Type:    models.EventMessageUpdated,
			Payload: response,
		})
		d.broadcastChatActivity(r.Context(), chatID)
	}
	httpjson.WriteJSON(w, http.StatusOK, response)
	return nil
}

// HandleDeleteMessage godoc
// @Summary      Удалить сообщение
// @Description  Удаляет сообщение только у текущего пользователя либо у всех участников
// @Tags         chats
// @Produce      json
// @Security     SessionCookie
// @Param        id path string true "ID чата" format(uuid)
// @Param        message_id path string true "ID сообщения" format(uuid)
// @Param        scope query string true "Область удаления" Enums(me, everyone)
// @Success      200 {object} MessageResponse
// @Failure      400 {object} httperrors.ErrorResponse
// @Failure      401 {object} httperrors.ErrorResponse
// @Failure      403 {object} httperrors.ErrorResponse
// @Failure      404 {object} httperrors.ErrorResponse
// @Router       /chats/{id}/messages/{message_id} [delete]
func (d *ChatDeliveryHttpImpl) HandleDeleteMessage(w http.ResponseWriter, r *http.Request) {
	userID, ok := middleware.UserIDFromContext(r.Context())
	if !ok {
		httperrors.WriteError(w, httperrors.NewUnauthorized("Authorization required"))
		return
	}

	chatID, messageID, invalidField := messagePathIDs(r)
	if invalidField != "" {
		httperrors.WriteError(w, httperrors.NewBadRequest("Invalid id", []httperrors.ErrorDetail{{Field: invalidField, Reason: "id must be a valid UUID"}}))
		return
	}
	scope := r.URL.Query().Get("scope")
	if scope != models.MessageDeleteScopeMe && scope != models.MessageDeleteScopeEveryone {
		httperrors.WriteError(w, httperrors.NewBadRequest("Invalid deletion scope", []httperrors.ErrorDetail{{Field: "scope", Reason: "scope must be me or everyone"}}))
		return
	}

	message, changed, err := d.chatUsecase.DeleteMessage(r.Context(), userID, chatID, messageID, scope)
	if err != nil {
		httperrors.WriteError(w, mapChatError(err))
		return
	}

	response := MessageToResponse(*message)
	if changed {
		event := models.Event{Type: models.EventMessageDeleted, Payload: response}
		if scope == models.MessageDeleteScopeMe {
			d.broadcaster.BroadcastToUser(userID, event)
			d.broadcaster.BroadcastToUser(userID, models.Event{
				Type:    models.EventChatActivity,
				Payload: ChatActivityPayload{ChatID: chatID},
			})
		} else {
			d.broadcaster.BroadcastToChat(chatID, event)
			d.broadcastChatActivity(r.Context(), chatID)
		}
	}
	httpjson.WriteJSON(w, http.StatusOK, response)
}

func messagePathIDs(r *http.Request) (uuid.UUID, uuid.UUID, string) {
	chatID, err := uuid.Parse(r.PathValue("id"))
	if err != nil || chatID == uuid.Nil {
		return uuid.Nil, uuid.Nil, "id"
	}
	messageID, err := uuid.Parse(r.PathValue("message_id"))
	if err != nil || messageID == uuid.Nil {
		return uuid.Nil, uuid.Nil, "message_id"
	}
	return chatID, messageID, ""
}
