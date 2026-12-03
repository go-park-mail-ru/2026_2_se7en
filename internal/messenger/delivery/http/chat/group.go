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

	event := models.Event{
		Type:    models.EventChatCreated,
		Payload: map[string]any{"chat_id": result.Chat.ID},
	}

	d.broadcaster.BroadcastToUser(userID, event)
	for _, memberID := range req.Members {
		d.broadcaster.BroadcastToUser(memberID, event)
	}

	httpjson.WriteJSON(w, http.StatusCreated, ChatDetailToResponse(result))
	return nil
}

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

	result, usecaseErr := d.chatUsecase.UpdateGroup(r.Context(), userID, chatID, req.Name, req.Description, req.SetDescription, req.IsPublic)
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
	d.broadcaster.BroadcastToUser(req.UserID, event)
	d.broadcastChatActivity(r.Context(), chatID)

	httpjson.WriteJSON(w, http.StatusCreated, memberResponse)
	return nil
}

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
	d.broadcaster.BroadcastToChat(chatID, models.Event{
		Type: models.EventMemberUpdated,
		Payload: map[string]any{
			"chat_id": chatID,
			"user_id": targetID,
			"role":    result.Role,
		},
	})
	d.broadcastChatActivity(r.Context(), chatID)
	httpjson.WriteJSON(w, http.StatusOK, memberResponse)
	return nil
}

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
