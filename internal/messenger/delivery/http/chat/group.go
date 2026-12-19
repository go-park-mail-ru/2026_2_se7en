package chat

import (
	"net/http"

	"github.com/go-park-mail-ru/2026_2_se7en/internal/infrastructure/http/avatar"
	"github.com/go-park-mail-ru/2026_2_se7en/internal/infrastructure/http/httperrors"
	httpjson "github.com/go-park-mail-ru/2026_2_se7en/internal/infrastructure/http/json"
	"github.com/go-park-mail-ru/2026_2_se7en/internal/infrastructure/http/middleware"
	"github.com/go-park-mail-ru/2026_2_se7en/internal/infrastructure/http/observability/logger"
	"github.com/go-park-mail-ru/2026_2_se7en/internal/messenger/models"
	"github.com/google/uuid"
)

// HandleCreateGroup godoc
// @Summary      Создать групповой чат
// @Description  Создаёт группу и добавляет указанных участников
// @Tags         chats
// @Accept       json
// @Produce      json
// @Security     SessionCookie
// @Param        request body CreateGroupRequest true "Данные группы"
// @Success      201 {object} ChatDetailResponse
// @Failure      400 {object} httperrors.ErrorResponse
// @Failure      401 {object} httperrors.ErrorResponse
// @Failure      404 {object} httperrors.ErrorResponse
// @Failure      500 {object} httperrors.ErrorResponse
// @Router       /chats/groups [post]
func (d *ChatDeliveryHttpImpl) HandleCreateGroup(w http.ResponseWriter, r *http.Request, req *CreateGroupRequest) *httperrors.HTTPError {

	userID, ok := middleware.UserIDFromContext(r.Context())
	if !ok {
		return httperrors.NewUnauthorized("Authorization required")
	}

	for _, memberID := range req.Members {
		if memberID == userID {
			return httperrors.NewBadRequest("Validation failed", []httperrors.ErrorDetail{{Field: "members", Reason: "Creator must not be included in members"}})
		}
	}

	result, err := d.chatUsecase.CreateGroup(r.Context(), userID, req.Name, req.Description, req.Members)
	if err != nil {
		d.log.ErrorContext(r.Context(), "HandleCreateGroup failed", logger.Error(err))

		return mapChatError(err)
	}

	d.broadcaster.BroadcastToUser(userID, models.Event{
		Type:    models.EventChatCreated,
		Payload: map[string]any{"chat_id": result.Chat.ID},
	})
	d.broadcaster.BroadcastToUsers(req.Members, models.Event{
		Type: models.EventChatCreated,
		Payload: map[string]any{
			"chat_id":    result.Chat.ID,
			"invited_to": models.ChatTypeGroup,
		},
	})

	httpjson.WriteJSON(w, http.StatusCreated, ChatDetailToResponse(result))
	return nil
}

// HandleUpdateGroup godoc
// @Summary      Изменить групповой чат
// @Description  Обновляет название и/или описание группы; set_description разрешает изменить или очистить описание
// @Tags         chats
// @Accept       json
// @Produce      json
// @Security     SessionCookie
// @Param        id path string true "ID группы (UUID)" format(uuid)
// @Param        request body UpdateGroupRequest true "Изменяемые поля"
// @Success      200 {object} ChatDetailResponse
// @Failure      400 {object} httperrors.ErrorResponse
// @Failure      401 {object} httperrors.ErrorResponse
// @Failure      403 {object} httperrors.ErrorResponse
// @Failure      404 {object} httperrors.ErrorResponse
// @Failure      500 {object} httperrors.ErrorResponse
// @Router       /chats/{id} [patch]
func (d *ChatDeliveryHttpImpl) HandleUpdateGroup(w http.ResponseWriter, r *http.Request, req *UpdateGroupRequest) *httperrors.HTTPError {

	userID, ok := middleware.UserIDFromContext(r.Context())
	if !ok {
		return httperrors.NewUnauthorized("Authorization required")
	}

	chatID, err := uuid.Parse(r.PathValue("id"))
	if err != nil || chatID == uuid.Nil {
		if err != nil {
			d.log.ErrorContext(r.Context(), "HandleUpdateGroup failed", logger.Error(err))
		}

		return httperrors.NewBadRequest("Invalid id", []httperrors.ErrorDetail{{Field: "id", Reason: "id must be a valid UUID"}})
	}

	result, usecaseErr := d.chatUsecase.UpdateGroup(r.Context(), userID, chatID, req.Name, req.Description, req.SetDescription, req.IsPublic, req.CommentsEnabled)
	if usecaseErr != nil {
		return mapChatError(usecaseErr)
	}

	d.broadcaster.BroadcastToChat(chatID, models.Event{
		Type:    models.EventChatUpdated,
		Payload: map[string]any{"chat_id": chatID},
	})
	d.broadcastChatActivity(r.Context(), chatID)
	httpjson.WriteJSON(w, http.StatusOK, ChatDetailToResponse(result))
	return nil
}

// HandleUploadGroupAvatar godoc
// @Summary      Загрузить или заменить аватар группы
// @Description  Только создатель или администратор. Файл JPEG, PNG или WebP до 5 МиБ; icon_url — путь относительно адреса backend.
// @Tags         chats
// @Accept       multipart/form-data
// @Produce      json
// @Security     SessionCookie
// @Param        id path string true "ID группы (UUID)" format(uuid)
// @Param        file formData file true "Аватар"
// @Success      200 {object} ChatDetailResponse
// @Failure      400 {object} httperrors.ErrorResponse
// @Failure      401 {object} httperrors.ErrorResponse
// @Failure      403 {object} httperrors.ErrorResponse
// @Failure      404 {object} httperrors.ErrorResponse
// @Failure      500 {object} httperrors.ErrorResponse
// @Router       /chats/{id}/avatar [put]
func (d *ChatDeliveryHttpImpl) HandleUploadGroupAvatar(w http.ResponseWriter, r *http.Request) {
	userID, ok := middleware.UserIDFromContext(r.Context())
	if !ok {
		httperrors.WriteError(w, httperrors.NewUnauthorized("Authorization required"))
		return
	}
	chatID, err := uuid.Parse(r.PathValue("id"))
	if err != nil || chatID == uuid.Nil {
		httperrors.WriteError(w, httperrors.NewBadRequest("Invalid id", nil))
		return
	}
	upload, closeFile, err := avatar.Extract(w, r)
	if err != nil {
		httperrors.WriteError(w, httperrors.NewBadRequest("Invalid avatar file", nil))
		return
	}
	defer closeFile()
	detail, err := d.chatUsecase.UploadGroupAvatar(r.Context(), userID, chatID, &models.FileUpload{
		Reader: upload.Reader, Filename: upload.Filename, Size: upload.Size, ContentType: upload.ContentType,
	})
	if err != nil {
		httperrors.WriteError(w, mapChatError(err))
		return
	}
	d.broadcaster.BroadcastToChat(chatID, models.Event{Type: models.EventChatUpdated, Payload: map[string]any{"chat_id": chatID}})
	d.broadcastChatActivity(r.Context(), chatID)
	httpjson.WriteJSON(w, http.StatusOK, ChatDetailToResponse(detail))
}

// HandleGetChatAvatar godoc
// @Summary Аватар чата
// @Description Возвращает аватар чата пользователю, которому доступен этот чат
// @Tags chats
// @Produce image/jpeg
// @Produce image/png
// @Produce image/webp
// @Security SessionCookie
// @Param id path string true "ID чата (UUID)" format(uuid)
// @Success 200 {file} binary
// @Failure 400 {object} httperrors.ErrorResponse
// @Failure 401 {object} httperrors.ErrorResponse
// @Failure 403 {object} httperrors.ErrorResponse
// @Failure 404 {object} httperrors.ErrorResponse
// @Failure 500 {object} httperrors.ErrorResponse
// @Router /chats/{id}/avatar [get]
func (d *ChatDeliveryHttpImpl) HandleGetChatAvatar(w http.ResponseWriter, r *http.Request) {
	userID, ok := middleware.UserIDFromContext(r.Context())
	if !ok {
		httperrors.WriteError(w, httperrors.NewUnauthorized("Authorization required"))
		return
	}
	chatID, err := uuid.Parse(r.PathValue("id"))
	if err != nil || chatID == uuid.Nil {
		httperrors.WriteError(w, httperrors.NewBadRequest("Invalid id", nil))
		return
	}

	content, err := d.chatUsecase.GetChatAvatarContent(r.Context(), userID, chatID)
	if err != nil {
		httperrors.WriteError(w, mapChatError(err))
		return
	}
	if content == nil || len(content.Content) == 0 {
		httperrors.WriteError(w, httperrors.NewNotFound("Avatar not found"))
		return
	}

	w.Header().Set("Content-Type", content.Type)
	w.Header().Set("Cache-Control", "private, max-age=3600, immutable")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(http.StatusOK)
	if _, err := w.Write(content.Content); err != nil {
		d.log.WarnContext(r.Context(), "HandleGetChatAvatar write failed", logger.Error(err))
	}
}

// HandleGetListMembers godoc
// @Summary      Участники чата
// @Description  Возвращает активных участников чата с ролями, профилями и статусом онлайн
// @Tags         chats
// @Produce      json
// @Security     SessionCookie
// @Param        id path string true "ID чата (UUID)" format(uuid)
// @Success      200 {object} ListMembersResponse
// @Failure      400 {object} httperrors.ErrorResponse
// @Failure      401 {object} httperrors.ErrorResponse
// @Failure      404 {object} httperrors.ErrorResponse
// @Failure      500 {object} httperrors.ErrorResponse
// @Router       /chats/{id}/members [get]
func (d *ChatDeliveryHttpImpl) HandleGetListMembers(w http.ResponseWriter, r *http.Request) {
	userID, ok := middleware.UserIDFromContext(r.Context())
	if !ok {
		httperrors.WriteError(w, httperrors.NewUnauthorized("Authorization required"))
		return
	}

	chatID, err := uuid.Parse(r.PathValue("id"))
	if err != nil || chatID == uuid.Nil {
		if err != nil {
			d.log.ErrorContext(r.Context(), "HandleGetListMembers failed", logger.Error(err))
		}

		httperrors.WriteError(w, httperrors.NewBadRequest("Invalid id", []httperrors.ErrorDetail{{Field: "id", Reason: "id must be a valid UUID"}}))
		return
	}

	result, err := d.chatUsecase.GetListMembers(r.Context(), userID, chatID)
	if err != nil {
		d.log.ErrorContext(r.Context(), "HandleGetListMembers failed", logger.Error(err))

		httperrors.WriteError(w, mapChatError(err))
		return
	}

	response := ChatMembersToResponse(result)
	for i, member := range result {
		response.Items[i].IsOnline = d.broadcaster.IsOnline(member.UserID)
	}
	httpjson.WriteJSON(w, http.StatusOK, response)
}

// HandleAddMember godoc
// @Summary      Добавить участника в группу
// @Description  Добавляет пользователя в группу и возвращает его данные
// @Tags         chats
// @Accept       json
// @Produce      json
// @Security     SessionCookie
// @Param        id path string true "ID группы (UUID)" format(uuid)
// @Param        request body AddMemberRequest true "ID нового участника"
// @Success      201 {object} ChatMemberResponse
// @Failure      400 {object} httperrors.ErrorResponse
// @Failure      401 {object} httperrors.ErrorResponse
// @Failure      403 {object} httperrors.ErrorResponse
// @Failure      404 {object} httperrors.ErrorResponse
// @Failure      409 {object} httperrors.ErrorResponse
// @Failure      500 {object} httperrors.ErrorResponse
// @Router       /chats/{id}/members [post]
func (d *ChatDeliveryHttpImpl) HandleAddMember(w http.ResponseWriter, r *http.Request, req *AddMemberRequest) *httperrors.HTTPError {

	userID, ok := middleware.UserIDFromContext(r.Context())
	if !ok {
		return httperrors.NewUnauthorized("Authorization required")
	}

	if req.UserID == userID {
		return httperrors.NewBadRequest("Validation failed", []httperrors.ErrorDetail{{Field: "user_id", Reason: "Cannot add yourself"}})
	}

	chatID, err := uuid.Parse(r.PathValue("id"))
	if err != nil || chatID == uuid.Nil {
		if err != nil {
			d.log.ErrorContext(r.Context(), "HandleAddMember failed", logger.Error(err))
		}

		return httperrors.NewBadRequest("Invalid id", []httperrors.ErrorDetail{{Field: "id", Reason: "id must be a valid UUID"}})
	}

	result, usecaseErr := d.chatUsecase.AddMember(r.Context(), userID, chatID, req.UserID)
	if usecaseErr != nil {
		return mapChatError(usecaseErr)
	}
	memberResponse := ChatMemberToResponse(*result)
	memberResponse.IsOnline = d.broadcaster.IsOnline(result.UserID)

	event := models.Event{
		Type: models.EventMemberAdded,
		Payload: map[string]any{
			"chat_id": chatID,
			"member":  memberResponse,
		},
	}

	d.broadcaster.BroadcastToChat(chatID, event)
	d.broadcaster.BroadcastToUser(req.UserID, models.Event{
		Type: models.EventMemberAdded,
		Payload: map[string]any{
			"chat_id":    chatID,
			"member":     memberResponse,
			"invited_to": result.ChatType,
		},
	})
	d.broadcastChatActivity(r.Context(), chatID)

	httpjson.WriteJSON(w, http.StatusCreated, memberResponse)
	return nil
}

// HandleUpdateMemberRole godoc
// @Summary      Изменить роль участника группы
// @Description  Только создатель группы может назначить участника администратором или вернуть его к роли участника
// @Tags         chats
// @Accept       json
// @Produce      json
// @Security     SessionCookie
// @Param        id path string true "ID группы (UUID)" format(uuid)
// @Param        user_id path string true "ID участника (UUID)" format(uuid)
// @Param        request body UpdateMemberRoleRequest true "Новая роль участника"
// @Success      200 {object} ChatMemberResponse
// @Failure      400 {object} httperrors.ErrorResponse
// @Failure      401 {object} httperrors.ErrorResponse
// @Failure      403 {object} httperrors.ErrorResponse
// @Failure      404 {object} httperrors.ErrorResponse
// @Failure      500 {object} httperrors.ErrorResponse
// @Router       /chats/{id}/members/{user_id}/role [patch]
func (d *ChatDeliveryHttpImpl) HandleUpdateMemberRole(w http.ResponseWriter, r *http.Request, req *UpdateMemberRoleRequest) *httperrors.HTTPError {
	userID, ok := middleware.UserIDFromContext(r.Context())
	if !ok {
		return httperrors.NewUnauthorized("Authorization required")
	}
	if req.Role != "admin" && req.Role != "member" {
		return httperrors.NewBadRequest("Validation failed", []httperrors.ErrorDetail{{Field: "role", Reason: "Role must be admin or member"}})
	}

	chatID, err := uuid.Parse(r.PathValue("id"))
	if err != nil || chatID == uuid.Nil {
		return httperrors.NewBadRequest("Invalid id", []httperrors.ErrorDetail{{Field: "id", Reason: "id must be a valid UUID"}})
	}
	targetID, err := uuid.Parse(r.PathValue("user_id"))
	if err != nil || targetID == uuid.Nil {
		return httperrors.NewBadRequest("Invalid user_id", []httperrors.ErrorDetail{{Field: "user_id", Reason: "user_id must be a valid UUID"}})
	}

	result, usecaseErr := d.chatUsecase.UpdateMemberRole(r.Context(), userID, chatID, targetID, req.Role)
	if usecaseErr != nil {
		return mapChatError(usecaseErr)
	}

	memberResponse := ChatMemberToResponse(*result)
	memberResponse.IsOnline = d.broadcaster.IsOnline(result.UserID)
	d.broadcaster.BroadcastToChat(chatID, memberUpdatedEvent(chatID, targetID, result.Role))
	d.broadcastChatActivity(r.Context(), chatID)
	httpjson.WriteJSON(w, http.StatusOK, memberResponse)
	return nil
}

// HandleChangeGroupCreator godoc
// @Summary      Передать роль создателя группы
// @Description  Прежний создатель остаётся участником или выходит из группы при leave=true
// @Tags         chats
// @Accept       json
// @Security     SessionCookie
// @Param        id path string true "ID группы (UUID)" format(uuid)
// @Param        request body ChangeGroupCreatorRequest true "Новый создатель и признак выхода"
// @Success      204 "Роль создателя передана"
// @Failure      400 {object} httperrors.ErrorResponse
// @Failure      401 {object} httperrors.ErrorResponse
// @Failure      403 {object} httperrors.ErrorResponse
// @Failure      404 {object} httperrors.ErrorResponse
// @Failure      500 {object} httperrors.ErrorResponse
// @Router       /chats/{id}/transfer-creator [post]
func (d *ChatDeliveryHttpImpl) HandleChangeGroupCreator(w http.ResponseWriter, r *http.Request, req *ChangeGroupCreatorRequest) *httperrors.HTTPError {
	userID, ok := middleware.UserIDFromContext(r.Context())
	if !ok {
		return httperrors.NewUnauthorized("Authorization required")
	}

	chatID, err := uuid.Parse(r.PathValue("id"))
	if err != nil || chatID == uuid.Nil {
		return httperrors.NewBadRequest("Invalid id", nil)
	}
	if req.UserID == uuid.Nil {
		return httperrors.NewBadRequest("Invalid user_id", nil)
	}

	if err := d.chatUsecase.ChangeGroupCreator(r.Context(), userID, chatID, req.UserID, req.Leave); err != nil {
		return mapChatError(err)
	}

	creatorEvent := memberUpdatedEvent(chatID, req.UserID, "creator")
	if req.Leave {
		d.broadcastMemberRemoved(chatID, userID)
		d.broadcastChatActivity(r.Context(), chatID, creatorEvent)
		d.broadcaster.BroadcastToUser(userID, models.Event{Type: models.EventChatActivity, Payload: ChatActivityPayload{ChatID: chatID}})
	} else {
		d.broadcastChatActivity(r.Context(), chatID, memberUpdatedEvent(chatID, userID, "member"), creatorEvent)
	}

	w.WriteHeader(http.StatusNoContent)
	return nil
}

func memberUpdatedEvent(chatID, userID uuid.UUID, role string) models.Event {
	return models.Event{
		Type: models.EventMemberUpdated,
		Payload: map[string]any{
			"chat_id": chatID,
			"user_id": userID,
			"role":    role,
		},
	}
}

// HandleRemoveMember godoc
// @Summary      Удалить участника из группы
// @Description  Удаляет участника группы или позволяет пользователю выйти из неё
// @Tags         chats
// @Security     SessionCookie
// @Param        id path string true "ID группы (UUID)" format(uuid)
// @Param        user_id path string true "ID участника (UUID)" format(uuid)
// @Success      204 "Участник удалён"
// @Failure      400 {object} httperrors.ErrorResponse
// @Failure      401 {object} httperrors.ErrorResponse
// @Failure      403 {object} httperrors.ErrorResponse
// @Failure      404 {object} httperrors.ErrorResponse
// @Failure      500 {object} httperrors.ErrorResponse
// @Router       /chats/{id}/members/{user_id} [delete]
func (d *ChatDeliveryHttpImpl) HandleRemoveMember(w http.ResponseWriter, r *http.Request) {
	userID, ok := middleware.UserIDFromContext(r.Context())
	if !ok {
		httperrors.WriteError(w, httperrors.NewUnauthorized("Authorization required"))
		return
	}

	chatID, err := uuid.Parse(r.PathValue("id"))
	if err != nil || chatID == uuid.Nil {
		if err != nil {
			d.log.ErrorContext(r.Context(), "HandleRemoveMember failed", logger.Error(err))
		}

		httperrors.WriteError(w, httperrors.NewBadRequest("Invalid id", []httperrors.ErrorDetail{{Field: "id", Reason: "id must be a valid UUID"}}))
		return
	}

	targetID, err := uuid.Parse(r.PathValue("user_id"))
	if err != nil || targetID == uuid.Nil {
		if err != nil {
			d.log.ErrorContext(r.Context(), "HandleRemoveMember failed", logger.Error(err))
		}

		httperrors.WriteError(w, httperrors.NewBadRequest("Invalid user_id", []httperrors.ErrorDetail{{Field: "user_id", Reason: "user_id must be a valid UUID"}}))
		return
	}

	if err := d.chatUsecase.RemoveMember(r.Context(), userID, chatID, targetID); err != nil {
		d.log.ErrorContext(r.Context(), "HandleRemoveMember failed", logger.Error(err))

		httperrors.WriteError(w, mapChatError(err))
		return
	}

	d.broadcastMemberRemoved(chatID, targetID)
	d.broadcastChatActivity(r.Context(), chatID)
	d.broadcaster.BroadcastToUsers([]uuid.UUID{targetID}, models.Event{Type: models.EventChatActivity, Payload: map[string]any{"chat_id": chatID}})

	w.WriteHeader(http.StatusNoContent)
}

// HandleLeaveGroup godoc
// @Summary      Выйти из группы
// @Description  Удаляет текущего пользователя из группы
// @Tags         chats
// @Security     SessionCookie
// @Param        id path string true "ID группы (UUID)" format(uuid)
// @Success      204 "Выход из группы выполнен"
// @Failure      400 {object} httperrors.ErrorResponse
// @Failure      401 {object} httperrors.ErrorResponse
// @Failure      403 {object} httperrors.ErrorResponse
// @Failure      404 {object} httperrors.ErrorResponse
// @Failure      500 {object} httperrors.ErrorResponse
// @Router       /chats/{id}/leave [delete]
func (d *ChatDeliveryHttpImpl) HandleLeaveGroup(w http.ResponseWriter, r *http.Request) {
	userID, ok := middleware.UserIDFromContext(r.Context())
	if !ok {
		httperrors.WriteError(w, httperrors.NewUnauthorized("Authorization required"))
		return
	}

	chatID, err := uuid.Parse(r.PathValue("id"))
	if err != nil || chatID == uuid.Nil {
		if err != nil {
			d.log.ErrorContext(r.Context(), "HandleLeaveGroup failed", logger.Error(err))
		}

		httperrors.WriteError(w, httperrors.NewBadRequest("Invalid id", []httperrors.ErrorDetail{{Field: "id", Reason: "id must be a valid UUID"}}))
		return
	}

	if err := d.chatUsecase.RemoveMember(r.Context(), userID, chatID, userID); err != nil {
		d.log.ErrorContext(r.Context(), "HandleLeaveGroup failed", logger.Error(err))

		httperrors.WriteError(w, mapChatError(err))
		return
	}

	d.broadcastMemberRemoved(chatID, userID)
	d.broadcastChatActivity(r.Context(), chatID)
	d.broadcaster.BroadcastToUsers([]uuid.UUID{userID}, models.Event{Type: models.EventChatActivity, Payload: map[string]any{"chat_id": chatID}})
	w.WriteHeader(http.StatusNoContent)
}

func (d *ChatDeliveryHttpImpl) broadcastMemberRemoved(chatID, userID uuid.UUID) {
	d.broadcaster.RevokeUserFromChat(userID, chatID)
	event := models.Event{
		Type: models.EventMemberRemoved,
		Payload: map[string]any{
			"chat_id": chatID,
			"user_id": userID,
		},
	}

	d.broadcaster.BroadcastToChat(chatID, event)
	d.broadcaster.BroadcastToUser(userID, event)
}
