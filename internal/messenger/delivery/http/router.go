package http

import (
	"log/slog"
	"net/http"

	httpjson "github.com/go-park-mail-ru/2026_2_se7en/internal/infrastructure/http/json"
	chatdelivery "github.com/go-park-mail-ru/2026_2_se7en/internal/messenger/delivery/http/chat"
)

type AuthMiddleware func(http.Handler) http.Handler

type RouterDependencies struct {
	AuthMiddleware AuthMiddleware
	Logger         *slog.Logger
	Chat           *chatdelivery.ChatDeliveryHttpImpl
	WebSocket      *chatdelivery.WSHandler
}

func RegisterRoutes(mux *http.ServeMux, deps RouterDependencies) {
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, _ *http.Request) {
		httpjson.WriteJSON(w, http.StatusOK, httpjson.HealthResponse{Status: "ok"})
	})
	mux.Handle("GET /messages/search", deps.AuthMiddleware(http.HandlerFunc(deps.Chat.HandleSearchMessages)))
	mux.Handle("GET /chats", deps.AuthMiddleware(http.HandlerFunc(deps.Chat.HandleGetListUserChats)))
	mux.Handle("GET /chats/{id}", deps.AuthMiddleware(http.HandlerFunc(deps.Chat.HandleGetChatDetail)))
	mux.Handle("GET /chats/{id}/avatar", deps.AuthMiddleware(http.HandlerFunc(deps.Chat.HandleGetChatAvatar)))
	mux.Handle("PATCH /chats/{id}/mute", deps.AuthMiddleware(httpjson.NewJSONDecoder(deps.Chat.HandleSetChatMute, deps.Logger)))
	mux.Handle("POST /chats/dialogs", deps.AuthMiddleware(httpjson.NewJSONDecoder(deps.Chat.HandleCreateDialog, deps.Logger)))
	mux.Handle("POST /chats/channels", deps.AuthMiddleware(httpjson.NewJSONDecoder(deps.Chat.HandleCreateChannel, deps.Logger)))
	mux.Handle("GET /chats/{id}/preview", deps.AuthMiddleware(http.HandlerFunc(deps.Chat.HandlePreviewChannel)))
	mux.Handle("POST /chats/{id}/subscribe", deps.AuthMiddleware(http.HandlerFunc(deps.Chat.HandleSubscribeChannel)))
	mux.Handle("PATCH /chats/{id}/read", deps.AuthMiddleware(httpjson.NewJSONDecoder(deps.Chat.HandleAdvanceChannelRead, deps.Logger)))
	mux.Handle("POST /chats/groups", deps.AuthMiddleware(httpjson.NewJSONDecoder(deps.Chat.HandleCreateGroup, deps.Logger)))
	mux.Handle("PATCH /chats/{id}", deps.AuthMiddleware(httpjson.NewJSONDecoder(deps.Chat.HandleUpdateGroup, deps.Logger)))
	mux.Handle("PUT /chats/{id}/avatar", deps.AuthMiddleware(http.HandlerFunc(deps.Chat.HandleUploadGroupAvatar)))
	mux.Handle("DELETE /chats/{id}", deps.AuthMiddleware(http.HandlerFunc(deps.Chat.HandleDeleteChat)))
	mux.Handle("POST /chats/{id}/hide", deps.AuthMiddleware(http.HandlerFunc(deps.Chat.HandleHideDialog)))
	mux.Handle("GET /chats/{id}/members", deps.AuthMiddleware(http.HandlerFunc(deps.Chat.HandleGetListMembers)))
	mux.Handle("POST /chats/{id}/members", deps.AuthMiddleware(httpjson.NewJSONDecoder(deps.Chat.HandleAddMember, deps.Logger)))
	mux.Handle("PATCH /chats/{id}/members/{user_id}/role", deps.AuthMiddleware(httpjson.NewJSONDecoder(deps.Chat.HandleUpdateMemberRole, deps.Logger)))
	mux.Handle("DELETE /chats/{id}/members/{user_id}", deps.AuthMiddleware(http.HandlerFunc(deps.Chat.HandleRemoveMember)))
	mux.Handle("POST /chats/{id}/transfer-creator", deps.AuthMiddleware(httpjson.NewJSONDecoder(deps.Chat.HandleChangeGroupCreator, deps.Logger)))
	mux.Handle("DELETE /chats/{id}/leave", deps.AuthMiddleware(http.HandlerFunc(deps.Chat.HandleLeaveGroup)))
	mux.Handle("GET /chats/{id}/messages", deps.AuthMiddleware(http.HandlerFunc(deps.Chat.HandleGetListMessages)))
	mux.Handle("GET /chats/{id}/messages/{message_id}/notification-preview", deps.AuthMiddleware(http.HandlerFunc(deps.Chat.HandleNotificationPreview)))
	mux.Handle("GET /chats/{id}/messages/{message_id}/comments", deps.AuthMiddleware(http.HandlerFunc(deps.Chat.HandleGetMessageComments)))
	mux.Handle("POST /chats/{id}/views", deps.AuthMiddleware(httpjson.NewJSONDecoder(deps.Chat.HandleRecordMessageViews, deps.Logger)))
	mux.Handle("POST /chats/{id}/messages", deps.AuthMiddleware(httpjson.NewJSONDecoder(deps.Chat.HandleCreateMessage, deps.Logger)))
	mux.Handle("PATCH /chats/{id}/messages/{message_id}", deps.AuthMiddleware(httpjson.NewJSONDecoder(deps.Chat.HandleUpdateMessage, deps.Logger)))
	mux.Handle("DELETE /chats/{id}/messages/{message_id}", deps.AuthMiddleware(http.HandlerFunc(deps.Chat.HandleDeleteMessage)))
	mux.Handle("POST /chats/{id}/uploads", deps.AuthMiddleware(http.HandlerFunc(deps.Chat.HandleUploadAttachment)))
	mux.Handle("GET /chats/{id}/attachments", deps.AuthMiddleware(http.HandlerFunc(deps.Chat.HandleListAttachments)))
	mux.Handle("GET /chats/{id}/attachments/{attachment_id}", deps.AuthMiddleware(http.HandlerFunc(deps.Chat.HandleReadAttachment)))
	mux.Handle("GET /chats/{id}/attachments/{attachment_id}/preview", deps.AuthMiddleware(http.HandlerFunc(deps.Chat.HandleReadAttachment)))
	mux.Handle("GET /chats/{id}/attachments/{attachment_id}/transcription", deps.AuthMiddleware(http.HandlerFunc(deps.Chat.HandleVoiceTranscription)))
	mux.Handle("POST /chats/{id}/attachments/{attachment_id}/transcription", deps.AuthMiddleware(http.HandlerFunc(deps.Chat.HandleVoiceTranscription)))
	mux.Handle("GET /ws", deps.AuthMiddleware(http.HandlerFunc(deps.WebSocket.HandleWS)))
}
