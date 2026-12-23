package chat

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	httpjson "github.com/go-park-mail-ru/2026_2_se7en/internal/infrastructure/http/json"
	"github.com/go-park-mail-ru/2026_2_se7en/internal/infrastructure/http/middleware"
	"github.com/go-park-mail-ru/2026_2_se7en/internal/messenger/models"
	"github.com/google/uuid"
)

type mockChatUsecase struct {
	recordViews      func(context.Context, uuid.UUID, uuid.UUID, []uuid.UUID) ([]models.MessageViewsCount, error)
	items            []*models.ChatListItem
	detail           *models.ChatDetail
	dialogStatus     models.DialogStatus
	members          []models.ChatMember
	member           *models.ChatMember
	messages         []models.Message
	replyToMessageID *uuid.UUID
	messageChanged   bool
	messageScope     string
	messageContent   string
	activeMemberIDs  []uuid.UUID
	isMember         bool
	readChanged      bool
	err              error
	called           bool
	userID           uuid.UUID
	chatID           uuid.UUID
	targetID         uuid.UUID
	limit            int
	chatType         string
	commentsEnabled  bool
}

func (m *mockChatUsecase) RecordMessageViews(ctx context.Context, userID, chatID uuid.UUID, ids []uuid.UUID) ([]models.MessageViewsCount, error) {
	return m.recordViews(ctx, userID, chatID, ids)
}

type mockBroadcaster struct {
	chatID       uuid.UUID
	userID       uuid.UUID
	userIDs      []uuid.UUID
	onlineUsers  map[uuid.UUID]bool
	event        models.Event
	events       []models.Event
	chatCalled   bool
	userCalled   bool
	revokeCalled bool
	removeCalled bool
}

func (m *mockBroadcaster) IsOnline(userID uuid.UUID) bool {
	return m.onlineUsers[userID]
}

func (m *mockBroadcaster) BroadcastToChat(chatID uuid.UUID, event models.Event) {
	m.chatCalled = true
	m.chatID = chatID
	m.event = event
	m.events = append(m.events, event)
}

func (m *mockBroadcaster) BroadcastToUser(userID uuid.UUID, event models.Event) {
	m.userCalled = true
	m.userID = userID
	m.userIDs = append(m.userIDs, userID)
	m.event = event
	m.events = append(m.events, event)
}

func (m *mockBroadcaster) BroadcastToUsers(userIDs []uuid.UUID, event models.Event) {
	for _, userID := range userIDs {
		m.BroadcastToUser(userID, event)
	}
}

func (m *mockBroadcaster) RevokeUserFromChat(userID, chatID uuid.UUID) {
	m.revokeCalled = true
	m.userID = userID
	m.chatID = chatID
}

func (m *mockBroadcaster) RemoveChat(chatID uuid.UUID) {
	m.removeCalled = true
	m.chatID = chatID
}

var _ Broadcaster = (*mockBroadcaster)(nil)

func TestChatDelivery_CreateGroup(t *testing.T) {
	userID := uuid.New()
	chatID := uuid.New()
	uc := &mockChatUsecase{detail: &models.ChatDetail{Chat: &models.Chat{ID: chatID, Name: "team", Type: "group"}, Role: "creator"}}
	req := httptest.NewRequest(http.MethodPost, "/chats/groups", strings.NewReader(`{"name":"team","members":[]}`))
	req = req.WithContext(middleware.NewAuthContext(req.Context(), userID))
	rec := httptest.NewRecorder()
	httpjson.NewJSONDecoder(newTestChatDeliveryHttpImpl(uc, &mockBroadcaster{}).HandleCreateGroup, slog.Default()).ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated || !uc.called {
		t.Fatalf("status = %d, called = %t, body = %s", rec.Code, uc.called, rec.Body.String())
	}
	var response ChatDetailResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil || response.Chat == nil || response.Chat.ID != chatID {
		t.Fatalf("unexpected response: %+v, err: %v", response, err)
	}
}

func TestChatDelivery_UpdateGroupBroadcastsOnlyOnSuccess(t *testing.T) {
	userID, chatID := uuid.New(), uuid.New()
	name := "Updated group"
	for _, tc := range []struct {
		name        string
		usecaseErr  error
		wantStatus  int
		wantPublish bool
	}{
		{name: "updated", wantStatus: http.StatusOK, wantPublish: true},
		{name: "forbidden", usecaseErr: models.ErrChatPermissionDenied, wantStatus: http.StatusForbidden},
	} {
		t.Run(tc.name, func(t *testing.T) {
			uc := &mockChatUsecase{
				detail: &models.ChatDetail{Chat: &models.Chat{ID: chatID, Name: name, Type: "group"}},
				err:    tc.usecaseErr,
			}
			broadcaster := &mockBroadcaster{}
			req := httptest.NewRequest(http.MethodPatch, "/chats/"+chatID.String(), strings.NewReader(`{"name":"Updated group"}`))
			req.SetPathValue("id", chatID.String())
			req = req.WithContext(middleware.NewAuthContext(req.Context(), userID))
			rec := httptest.NewRecorder()
			httpjson.NewJSONDecoder(newTestChatDeliveryHttpImpl(uc, broadcaster).HandleUpdateGroup, slog.Default()).ServeHTTP(rec, req)
			if rec.Code != tc.wantStatus || broadcaster.chatCalled != tc.wantPublish {
				t.Fatalf("status = %d, broadcast = %t, want status = %d, broadcast = %t", rec.Code, broadcaster.chatCalled, tc.wantStatus, tc.wantPublish)
			}
			if tc.wantPublish && (broadcaster.chatID != chatID || broadcaster.event.Type != models.EventChatUpdated || broadcaster.event.Payload.(map[string]any)["chat_id"] != chatID) {
				t.Fatalf("unexpected event: %+v", broadcaster.event)
			}
		})
	}
}

func TestChatDelivery_AddMemberBroadcastsMemberAndActivity(t *testing.T) {
	ownerID, chatID, memberID := uuid.New(), uuid.New(), uuid.New()
	lastName := "Demo"
	uc := &mockChatUsecase{member: &models.ChatMember{
		UserID:  memberID,
		Role:    "member",
		Profile: &models.MemberProfile{FirstName: "Dima", LastName: &lastName, Nickname: "dima"},
	}}
	broadcaster := &mockBroadcaster{onlineUsers: map[uuid.UUID]bool{memberID: true}}
	req := httptest.NewRequest(http.MethodPost, "/chats/"+chatID.String()+"/members", strings.NewReader(fmt.Sprintf(`{"user_id":%q}`, memberID)))
	req.SetPathValue("id", chatID.String())
	req = req.WithContext(middleware.NewAuthContext(req.Context(), ownerID))
	rec := httptest.NewRecorder()
	httpjson.NewJSONDecoder(newTestChatDeliveryHttpImpl(uc, broadcaster).HandleAddMember, slog.Default()).ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated || !uc.called {
		t.Fatalf("status = %d, called = %t, body = %s", rec.Code, uc.called, rec.Body.String())
	}
	if !broadcaster.chatCalled || broadcaster.chatID != chatID || !broadcaster.userCalled || broadcaster.userID != memberID {
		t.Fatalf("member events were not broadcast: %+v", broadcaster)
	}
	member, ok := broadcaster.event.Payload.(map[string]any)["member"].(ChatMemberResponse)
	if !ok || member.UserID != memberID || !member.IsOnline {
		t.Fatalf("broadcast member = %#v", broadcaster.event.Payload)
	}
}

func TestChatDelivery_DeleteChatBroadcastsAndRemovesChat(t *testing.T) {
	userID, chatID := uuid.New(), uuid.New()
	memberIDs := []uuid.UUID{uuid.New(), uuid.New()}
	uc := &mockChatUsecase{activeMemberIDs: memberIDs}
	broadcaster := &mockBroadcaster{}
	req := httptest.NewRequest(http.MethodDelete, "/chats/"+chatID.String(), nil)
	req.SetPathValue("id", chatID.String())
	req = req.WithContext(middleware.NewAuthContext(req.Context(), userID))
	rec := httptest.NewRecorder()

	newTestChatDeliveryHttpImpl(uc, broadcaster).HandleDeleteChat(rec, req)
	if rec.Code != http.StatusNoContent || !uc.called || uc.userID != userID || uc.chatID != chatID {
		t.Fatalf("status = %d, usecase called = %t, user = %s, chat = %s", rec.Code, uc.called, uc.userID, uc.chatID)
	}
	if broadcaster.chatCalled || !broadcaster.removeCalled || broadcaster.chatID != chatID || len(broadcaster.userIDs) != len(memberIDs) {
		t.Fatalf("chat deletion was not broadcast and removed: %+v", broadcaster)
	}
	for i, memberID := range memberIDs {
		if broadcaster.userIDs[i] != memberID || broadcaster.events[i].Type != models.EventChatDeleted || broadcaster.events[i].Payload.(map[string]any)["chat_id"] != chatID {
			t.Fatalf("unexpected deletion notification for member %s: %+v", memberID, broadcaster.events[i])
		}
	}
}

func TestChatDelivery_LeaveGroupRemovesCurrentUser(t *testing.T) {
	userID, chatID := uuid.New(), uuid.New()
	uc := &mockChatUsecase{}
	broadcaster := &mockBroadcaster{}
	req := httptest.NewRequest(http.MethodDelete, "/chats/"+chatID.String()+"/leave", nil)
	req.SetPathValue("id", chatID.String())
	req = req.WithContext(middleware.NewAuthContext(req.Context(), userID))
	rec := httptest.NewRecorder()

	newTestChatDeliveryHttpImpl(uc, broadcaster).HandleLeaveGroup(rec, req)
	if rec.Code != http.StatusNoContent || !uc.called || uc.userID != userID || uc.chatID != chatID || uc.targetID != userID {
		t.Fatalf("status = %d, usecase called = %t, actor = %s, chat = %s, target = %s", rec.Code, uc.called, uc.userID, uc.chatID, uc.targetID)
	}
	removed := false
	for _, event := range broadcaster.events {
		if event.Type == models.EventMemberRemoved {
			removed = true
		}
	}
	if !broadcaster.revokeCalled || !broadcaster.chatCalled || !broadcaster.userCalled || !removed {
		t.Fatalf("member removal was not broadcast: %+v", broadcaster)
	}
}

func TestChatDelivery_CreateDialogBroadcastsOnlyWhenVisibleForFirstTime(t *testing.T) {
	userID, peerID, chatID := uuid.New(), uuid.New(), uuid.New()
	tests := []struct {
		name    string
		status  models.DialogStatus
		userIDs []uuid.UUID
	}{
		{"created", models.DialogCreated, []uuid.UUID{userID, peerID}},
		{"restored", models.DialogRestored, []uuid.UUID{userID}},
		{"existing", models.DialogExisting, nil},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			uc := &mockChatUsecase{
				detail:       &models.ChatDetail{Chat: &models.Chat{ID: chatID, Type: "dialog"}},
				dialogStatus: tc.status,
			}
			broadcaster := &mockBroadcaster{}
			req := httptest.NewRequest(http.MethodPost, "/chats/dialogs", strings.NewReader(fmt.Sprintf(`{"peer_id":%q}`, peerID)))
			req = req.WithContext(middleware.NewAuthContext(req.Context(), userID))
			rec := httptest.NewRecorder()
			httpjson.NewJSONDecoder(newTestChatDeliveryHttpImpl(uc, broadcaster).HandleCreateDialog, slog.Default()).ServeHTTP(rec, req)
			if rec.Code != http.StatusOK || !uc.called {
				t.Fatalf("status = %d, called = %t, body = %s", rec.Code, uc.called, rec.Body.String())
			}
			if len(broadcaster.userIDs) != len(tc.userIDs) {
				t.Fatalf("broadcasts to %v, want %v", broadcaster.userIDs, tc.userIDs)
			}
			for i, id := range tc.userIDs {
				if broadcaster.userIDs[i] != id {
					t.Fatalf("broadcasts to %v, want %v", broadcaster.userIDs, tc.userIDs)
				}
			}
			if len(tc.userIDs) > 0 {
				if broadcaster.event.Type != models.EventChatCreated || broadcaster.event.Payload.(map[string]any)["chat_id"] != chatID {
					t.Fatalf("unexpected event: %+v", broadcaster.event)
				}
			}
		})
	}
}

func TestChatDelivery_AddMemberRejectsZeroID(t *testing.T) {
	uc := &mockChatUsecase{}
	req := httptest.NewRequest(http.MethodPost, "/chats/"+uuid.NewString()+"/members", strings.NewReader(`{"user_id":"00000000-0000-0000-0000-000000000000"}`))
	req.SetPathValue("id", uuid.NewString())
	req = req.WithContext(middleware.NewAuthContext(req.Context(), uuid.New()))
	rec := httptest.NewRecorder()
	httpjson.NewJSONDecoder(newTestChatDeliveryHttpImpl(uc, &mockBroadcaster{}).HandleAddMember, slog.Default()).ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest || uc.called {
		t.Fatalf("status = %d, called = %t, body = %s", rec.Code, uc.called, rec.Body.String())
	}
}

func TestChatDelivery_HideDialog(t *testing.T) {
	userID, chatID := uuid.New(), uuid.New()
	uc := &mockChatUsecase{}
	b := &mockBroadcaster{}
	req := httptest.NewRequest(http.MethodPost, "/chats/"+chatID.String()+"/hide", nil)
	req.SetPathValue("id", chatID.String())
	req = req.WithContext(middleware.NewAuthContext(req.Context(), userID))
	rec := httptest.NewRecorder()
	newTestChatDeliveryHttpImpl(uc, b).HandleHideDialog(rec, req)
	if rec.Code != http.StatusNoContent || !uc.called || !b.revokeCalled || !b.userCalled {
		t.Fatalf("status=%d uc=%t broadcaster=%+v", rec.Code, uc.called, b)
	}
}

func TestChatDelivery_GetMembersMapsPresence(t *testing.T) {
	userID, memberID, chatID := uuid.New(), uuid.New(), uuid.New()
	uc := &mockChatUsecase{members: []models.ChatMember{{UserID: memberID, Role: "member", Profile: &models.MemberProfile{Nickname: "friend"}}}}
	b := &mockBroadcaster{onlineUsers: map[uuid.UUID]bool{memberID: true}}
	req := httptest.NewRequest(http.MethodGet, "/chats/"+chatID.String()+"/members", nil)
	req.SetPathValue("id", chatID.String())
	req = req.WithContext(middleware.NewAuthContext(req.Context(), userID))
	rec := httptest.NewRecorder()
	newTestChatDeliveryHttpImpl(uc, b).HandleGetListMembers(rec, req)
	var got ListMembersResponse
	if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &got) != nil || len(got.Items) != 1 || !got.Items[0].IsOnline || got.Items[0].Profile.Nickname != "friend" {
		t.Fatalf("status=%d body=%s response=%+v", rec.Code, rec.Body.String(), got)
	}
}

func TestChatDelivery_UpdateRoleAndRemoveMember(t *testing.T) {
	userID, chatID, memberID := uuid.New(), uuid.New(), uuid.New()
	t.Run("update role", func(t *testing.T) {
		uc := &mockChatUsecase{member: &models.ChatMember{UserID: memberID, Role: "admin"}}
		b := &mockBroadcaster{}
		req := httptest.NewRequest(http.MethodPatch, "/chats/"+chatID.String()+"/members/"+memberID.String()+"/role", nil)
		req.SetPathValue("id", chatID.String())
		req.SetPathValue("user_id", memberID.String())
		req = req.WithContext(middleware.NewAuthContext(req.Context(), userID))
		rec := httptest.NewRecorder()
		if err := newTestChatDeliveryHttpImpl(uc, b).HandleUpdateMemberRole(rec, req, &UpdateMemberRoleRequest{Role: "admin"}); err != nil || rec.Code != http.StatusOK || !b.chatCalled || b.event.Type != models.EventMemberUpdated {
			t.Fatalf("status=%d err=%v event=%+v", rec.Code, err, b.event)
		}
	})
	t.Run("remove member", func(t *testing.T) {
		uc := &mockChatUsecase{}
		b := &mockBroadcaster{}
		req := httptest.NewRequest(http.MethodDelete, "/chats/"+chatID.String()+"/members/"+memberID.String(), nil)
		req.SetPathValue("id", chatID.String())
		req.SetPathValue("user_id", memberID.String())
		req = req.WithContext(middleware.NewAuthContext(req.Context(), userID))
		rec := httptest.NewRecorder()
		newTestChatDeliveryHttpImpl(uc, b).HandleRemoveMember(rec, req)
		if rec.Code != http.StatusNoContent || !uc.called || uc.targetID != memberID || !b.revokeCalled {
			t.Fatalf("status=%d uc=%+v broadcaster=%+v", rec.Code, uc, b)
		}
	})
}

func TestChatDelivery_CreateMessageBroadcasts(t *testing.T) {
	userID, chatID := uuid.New(), uuid.New()
	replyToID := uuid.New()
	content, replyContent := "message", "quoted message"
	uc := &mockChatUsecase{messages: []models.Message{{
		ID:      uuid.New(),
		UserID:  userID,
		ChatID:  chatID,
		Content: &content,
		Type:    "text",
		ReplyTo: &models.MessageReplyPreview{
			ID:       replyToID,
			UserID:   uuid.New(),
			Nickname: "alex",
			Content:  &replyContent,
		},
	}}}
	b := &mockBroadcaster{}
	req := httptest.NewRequest(http.MethodPost, "/chats/"+chatID.String()+"/messages", nil)
	req.SetPathValue("id", chatID.String())
	req = req.WithContext(middleware.NewAuthContext(req.Context(), userID))
	rec := httptest.NewRecorder()
	err := newTestChatDeliveryHttpImpl(uc, b).HandleCreateMessage(rec, req, &CreateMessageRequest{
		ReplyToMessageID: &replyToID,
		Content:          &content,
		Type:             "text",
	})
	if err != nil || rec.Code != http.StatusCreated || !b.chatCalled ||
		b.event.Type != models.EventMessageCreated || uc.replyToMessageID == nil ||
		*uc.replyToMessageID != replyToID {
		t.Fatalf("status=%d err=%v event=%+v reply=%v", rec.Code, err, b.event, uc.replyToMessageID)
	}
	broadcastMessage, ok := b.event.Payload.(MessageResponse)
	if !ok || broadcastMessage.ReplyTo == nil || broadcastMessage.ReplyTo.ID != replyToID ||
		broadcastMessage.ReplyTo.UserID != nil || broadcastMessage.ReplyTo.Nickname != "" ||
		broadcastMessage.ReplyTo.IsDeleted != nil {
		t.Fatalf("broadcast reply should contain only the target ID: %+v", b.event.Payload)
	}
	var response MessageResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil {
		t.Fatal(err)
	}
	if response.ReplyTo == nil || response.ReplyTo.Content == nil || *response.ReplyTo.Content != replyContent {
		t.Fatalf("HTTP response missing reply preview: %+v", response)
	}
}

func TestChatDelivery_UploadGroupAvatar(t *testing.T) {
	oldWD, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(t.TempDir()); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = os.Chdir(oldWD) }()
	userID, chatID := uuid.New(), uuid.New()
	uc := &mockChatUsecase{detail: &models.ChatDetail{Chat: &models.Chat{ID: chatID, Type: "group"}}}
	b := &mockBroadcaster{}
	body := &bytes.Buffer{}
	w := multipart.NewWriter(body)
	part, err := w.CreateFormFile("file", "avatar.png")
	if err != nil {
		t.Fatal(err)
	}
	_, _ = part.Write([]byte{0x89, 'P', 'N', 'G', 0x0d, 0x0a, 0x1a, 0x0a})
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPut, "/chats/"+chatID.String()+"/avatar", body)
	req.Header.Set("Content-Type", w.FormDataContentType())
	req.SetPathValue("id", chatID.String())
	req = req.WithContext(middleware.NewAuthContext(req.Context(), userID))
	rec := httptest.NewRecorder()
	newTestChatDeliveryHttpImpl(uc, b).HandleUploadGroupAvatar(rec, req)
	if rec.Code != http.StatusOK || !uc.called || !b.chatCalled {
		t.Fatalf("status=%d called=%t body=%s", rec.Code, uc.called, rec.Body.String())
	}
	files, _ := filepath.Glob(filepath.Join("uploads", "avatars", "*"))
	for _, file := range files {
		_ = os.Remove(file)
	}
}

func TestChatDelivery_GetListMessagesRejectsInvalidCursor(t *testing.T) {
	uc := &mockChatUsecase{}
	req := httptest.NewRequest(http.MethodGet, "/chats/"+uuid.NewString()+"/messages?before=bad", nil)
	req.SetPathValue("id", uuid.NewString())
	req = req.WithContext(middleware.NewAuthContext(req.Context(), uuid.New()))
	rec := httptest.NewRecorder()
	newTestChatDeliveryHttpImpl(uc, &mockBroadcaster{}).HandleGetListMessages(rec, req)
	if rec.Code != http.StatusBadRequest || uc.called {
		t.Fatalf("status = %d, called = %t, body = %s", rec.Code, uc.called, rec.Body.String())
	}
}

func TestChatDelivery_GetListMessagesIncludesReadState(t *testing.T) {
	userID, chatID, messageID := uuid.New(), uuid.New(), uuid.New()
	uc := &mockChatUsecase{messages: []models.Message{{
		ID:     messageID,
		ChatID: chatID,
		IsRead: true,
	}}}
	req := httptest.NewRequest(http.MethodGet, "/chats/"+chatID.String()+"/messages", nil)
	req.SetPathValue("id", chatID.String())
	req = req.WithContext(middleware.NewAuthContext(req.Context(), userID))
	rec := httptest.NewRecorder()

	newTestChatDeliveryHttpImpl(uc, &mockBroadcaster{}).HandleGetListMessages(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}
	var response ListMessagesResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil {
		t.Fatal(err)
	}
	if len(response.Items) != 1 || response.Items[0].ID != messageID || !response.Items[0].IsRead {
		t.Fatalf("unexpected messages: %+v", response.Items)
	}
}

func TestChatDelivery_RecordMessageViewsBroadcastsChangedCounts(t *testing.T) {
	userID, chatID, newView, oldView := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	ids := []uuid.UUID{newView, oldView}
	broadcaster := &mockBroadcaster{}
	usecase := &mockChatUsecase{
		recordViews: func(_ context.Context, user, chat uuid.UUID, messages []uuid.UUID) ([]models.MessageViewsCount, error) {
			if user != userID || chat != chatID || !slices.Equal(messages, ids) {
				t.Fatalf("record called with %v, %v, %v", user, chat, messages)
			}
			return []models.MessageViewsCount{
				{MessageID: newView, ViewsCount: 3, Changed: true},
				{MessageID: oldView, ViewsCount: 5},
			}, nil
		},
	}
	handler := newTestChatDeliveryHttpImpl(usecase, broadcaster)
	request := httptest.NewRequest(http.MethodPost, "/chats/"+chatID.String()+"/views", nil)
	request.SetPathValue("id", chatID.String())
	request = request.WithContext(middleware.NewAuthContext(request.Context(), userID))
	recorder := httptest.NewRecorder()
	if err := handler.HandleRecordMessageViews(recorder, request, &RecordMessageViewsRequest{MessageIDs: ids}); err != nil {
		t.Fatal(err)
	}
	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusOK)
	}
	var response RecordMessageViewsResponse
	if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
		t.Fatal(err)
	}
	want := []MessageViewCountResponse{
		{MessageID: newView, ViewsCount: 3},
		{MessageID: oldView, ViewsCount: 5},
	}
	if !slices.Equal(response.Items, want) {
		t.Fatalf("response = %+v, want %+v", response.Items, want)
	}
	if len(broadcaster.events) != 1 || broadcaster.chatID != chatID || broadcaster.event.Type != models.EventMessageViewsUpdated {
		t.Fatalf("unexpected broadcasts for %v: %+v", broadcaster.chatID, broadcaster.events)
	}
	payload, ok := broadcaster.event.Payload.(map[string]any)
	if !ok || payload["message_id"] != newView || payload["views_count"] != 3 {
		t.Fatalf("unexpected event payload %+v", broadcaster.event.Payload)
	}
}

func TestChatDelivery_BodyValidation(t *testing.T) {
	userID := uuid.New()
	memberID := uuid.New()
	pathID := uuid.NewString()
	stickerID := uuid.New()
	tests := []struct {
		name    string
		body    string
		handler func(*ChatDeliveryHttpImpl) http.Handler
	}{
		{"dialog missing peer", `{}`, func(d *ChatDeliveryHttpImpl) http.Handler {
			return httpjson.NewJSONDecoder(d.HandleCreateDialog, slog.Default())
		}},
		{"dialog self", fmt.Sprintf(`{"peer_id":%q}`, userID), func(d *ChatDeliveryHttpImpl) http.Handler {
			return httpjson.NewJSONDecoder(d.HandleCreateDialog, slog.Default())
		}},
		{"group empty name", `{ "name": " " }`, func(d *ChatDeliveryHttpImpl) http.Handler {
			return httpjson.NewJSONDecoder(d.HandleCreateGroup, slog.Default())
		}},
		{"group long name", fmt.Sprintf(`{"name":%q}`, strings.Repeat("я", 101)), func(d *ChatDeliveryHttpImpl) http.Handler {
			return httpjson.NewJSONDecoder(d.HandleCreateGroup, slog.Default())
		}},
		{"group long description", fmt.Sprintf(`{"name":"Group","description":%q}`, strings.Repeat("я", 501)), func(d *ChatDeliveryHttpImpl) http.Handler {
			return httpjson.NewJSONDecoder(d.HandleCreateGroup, slog.Default())
		}},
		{"group duplicate members", fmt.Sprintf(`{"name":"Group","members":[%q,%q]}`, memberID, memberID), func(d *ChatDeliveryHttpImpl) http.Handler {
			return httpjson.NewJSONDecoder(d.HandleCreateGroup, slog.Default())
		}},
		{"group creator member", fmt.Sprintf(`{"name":"Group","members":[%q]}`, userID), func(d *ChatDeliveryHttpImpl) http.Handler {
			return httpjson.NewJSONDecoder(d.HandleCreateGroup, slog.Default())
		}},
		{"update no changes", `{}`, func(d *ChatDeliveryHttpImpl) http.Handler {
			return httpjson.NewJSONDecoder(d.HandleUpdateGroup, slog.Default())
		}},
		{"update description without flag", `{"name":"Group","description":"new"}`, func(d *ChatDeliveryHttpImpl) http.Handler {
			return httpjson.NewJSONDecoder(d.HandleUpdateGroup, slog.Default())
		}},
		{"member missing id", `{}`, func(d *ChatDeliveryHttpImpl) http.Handler {
			return httpjson.NewJSONDecoder(d.HandleAddMember, slog.Default())
		}},
		{"member self", fmt.Sprintf(`{"user_id":%q}`, userID), func(d *ChatDeliveryHttpImpl) http.Handler {
			return httpjson.NewJSONDecoder(d.HandleAddMember, slog.Default())
		}},
		{"message empty content", `{"type":"text","content":""}`, func(d *ChatDeliveryHttpImpl) http.Handler {
			return httpjson.NewJSONDecoder(d.HandleCreateMessage, slog.Default())
		}},
		{"message both fields", fmt.Sprintf(`{"type":"text","content":"hi","sticker_id":%q}`, stickerID), func(d *ChatDeliveryHttpImpl) http.Handler {
			return httpjson.NewJSONDecoder(d.HandleCreateMessage, slog.Default())
		}},
		{"message long content", fmt.Sprintf(`{"type":"text","content":%q}`, strings.Repeat("я", 4097)), func(d *ChatDeliveryHttpImpl) http.Handler {
			return httpjson.NewJSONDecoder(d.HandleCreateMessage, slog.Default())
		}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			uc := &mockChatUsecase{}
			req := httptest.NewRequest(http.MethodPost, "/chats/"+pathID, strings.NewReader(tc.body))
			req.SetPathValue("id", pathID)
			req = req.WithContext(middleware.NewAuthContext(req.Context(), userID))
			rec := httptest.NewRecorder()
			tc.handler(newTestChatDeliveryHttpImpl(uc, &mockBroadcaster{})).ServeHTTP(rec, req)
			if rec.Code != http.StatusBadRequest || uc.called {
				t.Fatalf("status = %d, called = %t, body = %s", rec.Code, uc.called, rec.Body.String())
			}
		})
	}
}

func TestChatDelivery_GetListMessagesLimitValidation(t *testing.T) {
	for _, limit := range []string{"0", "51", "abc", "1&limit=2"} {
		t.Run(limit, func(t *testing.T) {
			uc := &mockChatUsecase{}
			req := httptest.NewRequest(http.MethodGet, "/chats/"+uuid.NewString()+"/messages?limit="+limit, nil)
			req.SetPathValue("id", uuid.NewString())
			req = req.WithContext(middleware.NewAuthContext(req.Context(), uuid.New()))
			rec := httptest.NewRecorder()
			newTestChatDeliveryHttpImpl(uc, &mockBroadcaster{}).HandleGetListMessages(rec, req)
			if rec.Code != http.StatusBadRequest || uc.called {
				t.Fatalf("status = %d, called = %t", rec.Code, uc.called)
			}
		})
	}
}

func TestMapChatError(t *testing.T) {
	cases := []struct {
		err    error
		status int
	}{
		{models.ErrChatNotFound, http.StatusNotFound},
		{models.ErrUserNotFound, http.StatusNotFound},
		{models.ErrMessageNotFound, http.StatusNotFound},
		{models.ErrMessageContentInvalid, http.StatusBadRequest},
		{models.ErrChatPermissionDenied, http.StatusForbidden},
		{models.ErrChatMemberExists, http.StatusConflict},
		{models.ErrInvalidChatOperation, http.StatusBadRequest},
		{errors.New("database failed"), http.StatusInternalServerError},
	}
	for _, tc := range cases {
		if got := mapChatError(tc.err).Status; got != tc.status {
			t.Errorf("error %v: status = %d, want %d", tc.err, got, tc.status)
		}
	}
}

func TestChatDelivery_GetChatDetailBranches(t *testing.T) {
	userID, chatID, peerID := uuid.New(), uuid.New(), uuid.New()
	request := func(id string, authenticated bool) *http.Request {
		req := httptest.NewRequest(http.MethodGet, "/chats/"+id, nil)
		req.SetPathValue("id", id)
		if authenticated {
			req = req.WithContext(middleware.NewAuthContext(req.Context(), userID))
		}
		return req
	}
	uc := &mockChatUsecase{}
	delivery := newTestChatDeliveryHttpImpl(uc, &mockBroadcaster{})
	response := httptest.NewRecorder()
	delivery.HandleGetChatDetail(response, request(chatID.String(), false))
	if response.Code != http.StatusUnauthorized {
		t.Fatalf("unauthenticated detail status = %d", response.Code)
	}
	response = httptest.NewRecorder()
	delivery.HandleGetChatDetail(response, request("bad-id", true))
	if response.Code != http.StatusBadRequest {
		t.Fatalf("invalid id status = %d", response.Code)
	}
	response = httptest.NewRecorder()
	d := newTestChatDeliveryHttpImpl(uc, &mockBroadcaster{})
	d.HandleGetChatDetail(response, request(uuid.Nil.String(), true))
	if response.Code != http.StatusBadRequest {
		t.Fatalf("nil id status = %d", response.Code)
	}

	uc.err = models.ErrChatNotFound
	response = httptest.NewRecorder()
	d.HandleGetChatDetail(response, request(chatID.String(), true))
	if response.Code != http.StatusNotFound {
		t.Fatalf("not found status = %d", response.Code)
	}
	uc.err = errors.New("database failure")
	response = httptest.NewRecorder()
	d.HandleGetChatDetail(response, request(chatID.String(), true))
	if response.Code != http.StatusInternalServerError {
		t.Fatalf("database error status = %d", response.Code)
	}

	uc.err = nil
	uc.detail = &models.ChatDetail{Chat: &models.Chat{ID: chatID, Type: "dialog"}, PeerID: &peerID, Role: "member"}
	broadcaster := &mockBroadcaster{onlineUsers: map[uuid.UUID]bool{peerID: true}}
	d = newTestChatDeliveryHttpImpl(uc, broadcaster)
	response = httptest.NewRecorder()
	d.HandleGetChatDetail(response, request(chatID.String(), true))
	if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), `"is_online":true`) {
		t.Fatalf("dialog response = %d %s", response.Code, response.Body.String())
	}
	uc.detail = &models.ChatDetail{Chat: &models.Chat{ID: chatID, Type: "group"}, Role: "member"}
	response = httptest.NewRecorder()
	d.HandleGetChatDetail(response, request(chatID.String(), true))
	if response.Code != http.StatusOK {
		t.Fatalf("group response status = %d", response.Code)
	}
}

func (m *mockChatUsecase) IsMember(ctx context.Context, userID, chatID uuid.UUID) (*models.ChatMembership, error) {
	m.called = true
	return &models.ChatMembership{IsMember: m.isMember}, m.err
}

func (m *mockChatUsecase) GetActiveMemberIDs(context.Context, uuid.UUID) ([]uuid.UUID, error) {
	return m.activeMemberIDs, m.err
}

func (m *mockChatUsecase) GetNewMessageRecipients(_ context.Context, _, senderID uuid.UUID) (notify, activityOnly []uuid.UUID, err error) {
	for _, id := range m.activeMemberIDs {
		if id == senderID {
			activityOnly = append(activityOnly, id)
		} else {
			notify = append(notify, id)
		}
	}
	return notify, activityOnly, m.err
}

func (m *mockChatUsecase) SetChatMuted(context.Context, uuid.UUID, uuid.UUID, bool) error {
	return m.err
}

func (m *mockChatUsecase) GetListUserChats(_ context.Context, _ uuid.UUID, limit int, chatType string, _ *time.Time, _ uuid.UUID, _ string) ([]*models.ChatListItem, error) {
	m.called = true
	m.limit = limit
	m.chatType = chatType
	return m.items, m.err
}

func (m *mockChatUsecase) GetChatDetail(context.Context, uuid.UUID, uuid.UUID) (*models.ChatDetail, error) {
	m.called = true
	return m.detail, m.err
}

func (m *mockChatUsecase) GetChatAvatarContent(context.Context, uuid.UUID, uuid.UUID) (*models.AvatarContent, error) {
	return nil, m.err
}

func (m *mockChatUsecase) CreateDialog(context.Context, uuid.UUID, uuid.UUID) (*models.ChatDetail, models.DialogStatus, error) {
	m.called = true
	return m.detail, m.dialogStatus, m.err
}

func (m *mockChatUsecase) HideDialog(context.Context, uuid.UUID, uuid.UUID) error {
	m.called = true
	return m.err
}

func (m *mockChatUsecase) CreateChannel(_ context.Context, userID uuid.UUID, name string, _ *string, _ bool, commentsEnabled bool) (*models.ChatDetail, error) {
	m.userID, m.messageContent, m.called = userID, name, true
	m.commentsEnabled = commentsEnabled
	return m.detail, m.err
}

func (m *mockChatUsecase) AdvanceChannelRead(_ context.Context, userID, chatID, messageID uuid.UUID) (bool, error) {
	m.userID, m.chatID, m.targetID = userID, chatID, messageID
	return m.readChanged, m.err
}

func (m *mockChatUsecase) CreateGroup(context.Context, uuid.UUID, string, *string, []uuid.UUID) (*models.ChatDetail, error) {
	m.called = true
	return m.detail, m.err
}

func (m *mockChatUsecase) UpdateGroup(context.Context, uuid.UUID, uuid.UUID, *string, *string, bool, *bool, *bool) (*models.ChatDetail, error) {
	m.called = true
	return m.detail, m.err
}

func (m *mockChatUsecase) UploadGroupAvatar(context.Context, uuid.UUID, uuid.UUID, *models.FileUpload) (*models.ChatDetail, error) {
	m.called = true
	return m.detail, m.err
}

func (m *mockChatUsecase) DeleteChat(_ context.Context, userID, chatID uuid.UUID) error {
	m.called = true
	m.userID = userID
	m.chatID = chatID
	return m.err
}

func (m *mockChatUsecase) GetListMembers(context.Context, uuid.UUID, uuid.UUID) ([]models.ChatMember, error) {
	m.called = true
	return m.members, m.err
}

func (m *mockChatUsecase) AddMember(context.Context, uuid.UUID, uuid.UUID, uuid.UUID) (*models.ChatMember, error) {
	m.called = true
	return m.member, m.err
}

func (m *mockChatUsecase) UpdateMemberRole(context.Context, uuid.UUID, uuid.UUID, uuid.UUID, string) (*models.ChatMember, error) {
	m.called = true
	return m.member, m.err
}

func (m *mockChatUsecase) ChangeGroupCreator(context.Context, uuid.UUID, uuid.UUID, uuid.UUID, bool) error {
	m.called = true
	return m.err
}

func (m *mockChatUsecase) RemoveMember(_ context.Context, userID, chatID, targetID uuid.UUID) error {
	m.called = true
	m.userID = userID
	m.chatID = chatID
	m.targetID = targetID
	return m.err
}

func (m *mockChatUsecase) SearchMessages(context.Context, uuid.UUID, *uuid.UUID, *uuid.UUID, int, string) ([]models.Message, error) {
	return m.messages, m.err
}

func (m *mockChatUsecase) GetInitialMessageWindow(ctx context.Context, userID, chatID uuid.UUID, limit int) (models.InitialMessageWindow, error) {
	return models.InitialMessageWindow{Items: m.messages}, m.err
}

func (m *mockChatUsecase) GetForwardMessages(context.Context, uuid.UUID, uuid.UUID, int, *uuid.UUID) ([]models.Message, error) {
	return m.messages, m.err
}

func (m *mockChatUsecase) GetNotificationPreview(context.Context, uuid.UUID, uuid.UUID, uuid.UUID) (*models.NotificationPreview, error) {
	return nil, m.err
}

func (m *mockChatUsecase) GetListMessages(context.Context, uuid.UUID, uuid.UUID, int, *uuid.UUID) ([]models.Message, error) {
	m.called = true
	return m.messages, m.err
}

func (m *mockChatUsecase) GetMessageComments(context.Context, uuid.UUID, uuid.UUID, uuid.UUID, int, *uuid.UUID) ([]models.Message, error) {
	m.called = true
	return m.messages, m.err
}

func (m *mockChatUsecase) CreateMessage(ctx context.Context, userID, chatID uuid.UUID, replyToMessageID, stickerID *uuid.UUID, content *string, messageType string) (*models.Message, error) {
	m.called = true
	m.replyToMessageID = replyToMessageID
	if len(m.messages) > 0 {
		return &m.messages[0], m.err
	} else {
		return nil, m.err
	}
}

func (m *mockChatUsecase) UpdateMessage(_ context.Context, userID, chatID, messageID uuid.UUID, content string) (*models.Message, bool, error) {
	m.called = true
	m.userID, m.chatID, m.targetID = userID, chatID, messageID
	m.messageContent = content
	if len(m.messages) == 0 {
		return nil, m.messageChanged, m.err
	}
	return &m.messages[0], m.messageChanged, m.err
}

func (m *mockChatUsecase) DeleteMessage(_ context.Context, userID, chatID, messageID uuid.UUID, scope string) (*models.Message, bool, error) {
	m.called = true
	m.userID, m.chatID, m.targetID = userID, chatID, messageID
	m.messageScope = scope
	if len(m.messages) == 0 {
		return nil, m.messageChanged, m.err
	}
	message := m.messages[0]
	message.IsDeleted = true
	message.DeletedForMe = scope == models.MessageDeleteScopeMe
	message.Content = nil
	return &message, m.messageChanged, m.err
}

func (m *mockChatUsecase) MarkMessageRead(ctx context.Context, userID, chatID, messageID uuid.UUID) (bool, error) {
	m.called = true
	return m.readChanged, m.err
}

func TestChatDelivery_UpdateMessageBroadcastsOnlyWhenChanged(t *testing.T) {
	userID, chatID, messageID := uuid.New(), uuid.New(), uuid.New()
	for _, changed := range []bool{false, true} {
		t.Run(fmt.Sprintf("changed=%t", changed), func(t *testing.T) {
			uc := &mockChatUsecase{
				messages:       []models.Message{{ID: messageID, UserID: userID, ChatID: chatID, Type: "text", IsEdited: true}},
				messageChanged: changed,
			}
			broadcaster := &mockBroadcaster{}
			req := httptest.NewRequest(http.MethodPatch, "/chats/"+chatID.String()+"/messages/"+messageID.String(), strings.NewReader(`{"content":"updated"}`))
			req.SetPathValue("id", chatID.String())
			req.SetPathValue("message_id", messageID.String())
			req = req.WithContext(middleware.NewAuthContext(req.Context(), userID))
			rec := httptest.NewRecorder()

			httpjson.NewJSONDecoder(newTestChatDeliveryHttpImpl(uc, broadcaster).HandleUpdateMessage, slog.Default()).ServeHTTP(rec, req)

			if rec.Code != http.StatusOK || uc.messageContent != "updated" {
				t.Fatalf("status=%d content=%q body=%s", rec.Code, uc.messageContent, rec.Body.String())
			}
			if broadcaster.chatCalled != changed {
				t.Fatalf("broadcast called=%t, want %t", broadcaster.chatCalled, changed)
			}
		})
	}
}

func TestChatDelivery_UpdateMessageRejectsBlankContent(t *testing.T) {
	for _, content := range []string{"", " \t\n "} {
		chatID, messageID, userID := uuid.New(), uuid.New(), uuid.New()
		uc := &mockChatUsecase{}
		req := httptest.NewRequest(http.MethodPatch, "/chats/"+chatID.String()+"/messages/"+messageID.String(), strings.NewReader(fmt.Sprintf(`{"content":%q}`, content)))
		req.SetPathValue("id", chatID.String())
		req.SetPathValue("message_id", messageID.String())
		req = req.WithContext(middleware.NewAuthContext(req.Context(), userID))
		rec := httptest.NewRecorder()

		httpjson.NewJSONDecoder(newTestChatDeliveryHttpImpl(uc, &mockBroadcaster{}).HandleUpdateMessage, slog.Default()).ServeHTTP(rec, req)
		if rec.Code != http.StatusBadRequest || uc.called {
			t.Fatalf("content=%q status=%d called=%t", content, rec.Code, uc.called)
		}
	}
}

func TestChatDelivery_DeleteMessageBroadcastsForSelectedScope(t *testing.T) {
	userID, chatID, messageID := uuid.New(), uuid.New(), uuid.New()
	for _, scope := range []string{models.MessageDeleteScopeMe, models.MessageDeleteScopeEveryone} {
		t.Run(scope, func(t *testing.T) {
			uc := &mockChatUsecase{
				messages:        []models.Message{{ID: messageID, UserID: userID, ChatID: chatID, Type: "text"}},
				messageChanged:  true,
				activeMemberIDs: []uuid.UUID{userID},
			}
			broadcaster := &mockBroadcaster{}
			req := httptest.NewRequest(http.MethodDelete, "/chats/"+chatID.String()+"/messages/"+messageID.String()+"?scope="+scope, nil)
			req.SetPathValue("id", chatID.String())
			req.SetPathValue("message_id", messageID.String())
			req = req.WithContext(middleware.NewAuthContext(req.Context(), userID))
			rec := httptest.NewRecorder()

			newTestChatDeliveryHttpImpl(uc, broadcaster).HandleDeleteMessage(rec, req)

			if rec.Code != http.StatusOK || uc.messageScope != scope {
				t.Fatalf("status=%d scope=%q body=%s", rec.Code, uc.messageScope, rec.Body.String())
			}
			if scope == models.MessageDeleteScopeMe {
				if !broadcaster.userCalled || broadcaster.chatCalled {
					t.Fatalf("user broadcast=%t chat broadcast=%t", broadcaster.userCalled, broadcaster.chatCalled)
				}
			} else if !broadcaster.chatCalled {
				t.Fatal("expected chat broadcast for global deletion")
			}
			activity, ok := broadcaster.event.Payload.(ChatActivityPayload)
			if broadcaster.event.Type != models.EventChatActivity || !ok || activity.ChatID != chatID {
				t.Fatalf("unexpected chat activity event: %+v", broadcaster.event)
			}
		})
	}
}

func TestChatDelivery_DeleteMessageRejectsUnknownScope(t *testing.T) {
	chatID, messageID, userID := uuid.New(), uuid.New(), uuid.New()
	uc := &mockChatUsecase{}
	req := httptest.NewRequest(http.MethodDelete, "/chats/"+chatID.String()+"/messages/"+messageID.String()+"?scope=all", nil)
	req.SetPathValue("id", chatID.String())
	req.SetPathValue("message_id", messageID.String())
	req = req.WithContext(middleware.NewAuthContext(req.Context(), userID))
	rec := httptest.NewRecorder()

	newTestChatDeliveryHttpImpl(uc, &mockBroadcaster{}).HandleDeleteMessage(rec, req)
	if rec.Code != http.StatusBadRequest || uc.called {
		t.Fatalf("status=%d called=%t", rec.Code, uc.called)
	}
}

func TestChatDelivery_UpdateMessageDoesNotBroadcastOnUsecaseError(t *testing.T) {
	userID, chatID, messageID := uuid.New(), uuid.New(), uuid.New()
	uc := &mockChatUsecase{err: models.ErrChatPermissionDenied}
	broadcaster := &mockBroadcaster{}
	req := httptest.NewRequest(http.MethodPatch, "/chats/"+chatID.String()+"/messages/"+messageID.String(), strings.NewReader(`{"content":"updated"}`))
	req.SetPathValue("id", chatID.String())
	req.SetPathValue("message_id", messageID.String())
	req = req.WithContext(middleware.NewAuthContext(req.Context(), userID))
	rec := httptest.NewRecorder()

	httpjson.NewJSONDecoder(newTestChatDeliveryHttpImpl(uc, broadcaster).HandleUpdateMessage, slog.Default()).ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden || !uc.called || broadcaster.chatCalled || broadcaster.userCalled {
		t.Fatalf("status=%d called=%t chat broadcast=%t user broadcast=%t", rec.Code, uc.called, broadcaster.chatCalled, broadcaster.userCalled)
	}
}

func TestChatDelivery_DeleteMessageDoesNotBroadcastWhenUnchanged(t *testing.T) {
	userID, chatID, messageID := uuid.New(), uuid.New(), uuid.New()
	uc := &mockChatUsecase{
		messages:       []models.Message{{ID: messageID, UserID: userID, ChatID: chatID, Type: "text"}},
		messageChanged: false,
	}
	broadcaster := &mockBroadcaster{}
	req := httptest.NewRequest(
		http.MethodDelete,
		"/chats/"+chatID.String()+"/messages/"+messageID.String()+"?scope="+models.MessageDeleteScopeMe,
		nil,
	)
	req.SetPathValue("id", chatID.String())
	req.SetPathValue("message_id", messageID.String())
	req = req.WithContext(middleware.NewAuthContext(req.Context(), userID))
	rec := httptest.NewRecorder()

	newTestChatDeliveryHttpImpl(uc, broadcaster).HandleDeleteMessage(rec, req)
	if rec.Code != http.StatusOK || !uc.called || uc.messageScope != models.MessageDeleteScopeMe {
		t.Fatalf("status=%d called=%t scope=%q", rec.Code, uc.called, uc.messageScope)
	}
	if broadcaster.chatCalled || broadcaster.userCalled {
		t.Fatalf("unexpected broadcasts: chat=%t user=%t", broadcaster.chatCalled, broadcaster.userCalled)
	}
}

func TestMessageToResponseHidesDeletedContent(t *testing.T) {
	content := "private text"
	stickerID := uuid.New()

	response := MessageToResponse(models.Message{
		Content:   &content,
		StickerID: &stickerID,
		IsDeleted: true,
	})
	if response.Content != nil || response.StickerID != nil || !response.IsDeleted {
		t.Fatalf("deleted message response exposes content: %+v", response)
	}
}

func TestMessageToResponseIncludesAndRedactsReplyPreview(t *testing.T) {
	replyID, authorID := uuid.New(), uuid.New()
	content := "quoted text"
	response := MessageToResponse(models.Message{ReplyTo: &models.MessageReplyPreview{
		ID: replyID, UserID: authorID, Nickname: "alex", Content: &content,
	}})
	if response.ReplyTo == nil || response.ReplyTo.ID != replyID || response.ReplyTo.UserID == nil ||
		*response.ReplyTo.UserID != authorID || response.ReplyTo.Nickname != "alex" ||
		response.ReplyTo.Content == nil || *response.ReplyTo.Content != content {
		t.Fatalf("reply preview missing from response: %+v", response)
	}

	response = MessageToResponse(models.Message{ReplyTo: &models.MessageReplyPreview{ID: replyID}})
	if response.ReplyTo == nil || response.ReplyTo.ID != replyID || response.ReplyTo.UserID != nil {
		t.Fatalf("reply target should remain available without author data: %+v", response.ReplyTo)
	}

	response = MessageToResponse(models.Message{ReplyTo: &models.MessageReplyPreview{
		ID: replyID, UserID: authorID, Nickname: "alex", Content: &content, IsDeleted: true,
	}})
	if response.ReplyTo == nil || response.ReplyTo.IsDeleted == nil || !*response.ReplyTo.IsDeleted || response.ReplyTo.Content != nil {
		t.Fatalf("deleted reply preview exposes content: %+v", response.ReplyTo)
	}
}

var _ ChatUsecase = (*mockChatUsecase)(nil)

func newTestChatDeliveryHttpImpl(uc *mockChatUsecase, broadcaster Broadcaster) *ChatDeliveryHttpImpl {
	return NewChatDeliveryHttpImpl(uc, broadcaster, slog.Default())
}

func performAuthenticatedChatRequest(target string, uc *mockChatUsecase, userID uuid.UUID) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodGet, target, nil)
	req = req.WithContext(middleware.NewAuthContext(req.Context(), userID))
	rec := httptest.NewRecorder()

	newTestChatDeliveryHttpImpl(uc, &mockBroadcaster{}).HandleGetListUserChats(rec, req)
	return rec
}

func TestChatDelivery_HandleGetListUserChats_RequiresAuth(t *testing.T) {
	uc := &mockChatUsecase{}
	req := httptest.NewRequest(http.MethodGet, "/chats", nil)
	rec := httptest.NewRecorder()

	newTestChatDeliveryHttpImpl(uc, &mockBroadcaster{}).HandleGetListUserChats(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusUnauthorized)
	}
	if uc.called {
		t.Fatal("usecase should not be called without auth")
	}
}

func TestChatDelivery_HandleGetListUserChats_QueryValidation(t *testing.T) {
	tests := []struct {
		name   string
		target string
	}{
		{name: "non-numeric limit", target: "/chats?limit=nope"},
		{name: "duplicate limit", target: "/chats?limit=1&limit=2"},
		{name: "empty type", target: "/chats?type="},
		{name: "duplicate type", target: "/chats?type=group&type=dialog"},
		{name: "zero limit", target: "/chats?limit=0"},
		{name: "excessive limit", target: "/chats?limit=51"},
		{name: "invalid type", target: "/chats?type=invalid"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			uc := &mockChatUsecase{}
			rec := performAuthenticatedChatRequest(tt.target, uc, uuid.New())

			if rec.Code != http.StatusBadRequest {
				t.Fatalf("status = %d, want %d (body: %s)", rec.Code, http.StatusBadRequest, rec.Body.String())
			}
			if uc.called {
				t.Fatal("usecase called for invalid query format")
			}
		})
	}
}

func TestChatDelivery_HandleGetListUserChats_Success(t *testing.T) {
	userID := uuid.New()
	chatID := uuid.New()
	msgID := uuid.New()
	msgContent := "Hello"

	uc := &mockChatUsecase{
		items: []*models.ChatListItem{
			{
				Chat: &models.Chat{
					ID:           chatID,
					Name:         "team",
					Type:         "group",
					MembersCount: 5,
				},
				LastMessage: &models.MessagePreview{
					ID:      msgID,
					Content: &msgContent,
					Type:    "text",
				},
			},
		},
	}

	rec := performAuthenticatedChatRequest("/chats?limit=10&type=group", uc, userID)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d (body: %s)", rec.Code, http.StatusOK, rec.Body.String())
	}
	if !uc.called {
		t.Fatal("usecase was not called")
	}
	if uc.limit != 11 || uc.chatType != "group" {
		t.Fatalf("usecase query = (limit %d, type %q), want (11, group)", uc.limit, uc.chatType)
	}

	var response ListChatsResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil {
		t.Fatalf("decode response: %v", err)
	}

	if len(response.Items) != 1 {
		t.Fatalf("expected 1 item, got %d", len(response.Items))
	}
	if response.Items[0].Name != "team" || response.Items[0].Type != "group" {
		t.Errorf("unexpected item data: %+v", response.Items[0])
	}
	if response.Items[0].LastMessage == nil || *response.Items[0].LastMessage.Content != "Hello" {
		t.Errorf("unexpected last message data: %+v", response.Items[0].LastMessage)
	}
}

func TestChatDelivery_HandleGetListUserChats_DatabaseErrors(t *testing.T) {
	tests := []struct {
		name       string
		err        error
		wantStatus int
	}{
		{name: "invalid limit", err: errInvalidChatLimit, wantStatus: http.StatusBadRequest},
		{name: "invalid type", err: errInvalidChatType, wantStatus: http.StatusBadRequest},
		{name: "unknown database error", err: errors.New("db down"), wantStatus: http.StatusInternalServerError},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			uc := &mockChatUsecase{err: tt.err}
			rec := performAuthenticatedChatRequest("/chats", uc, uuid.New())

			if rec.Code != tt.wantStatus {
				t.Fatalf("status = %d, want %d (body: %s)", rec.Code, tt.wantStatus, rec.Body.String())
			}
		})
	}
}

func (m *mockChatUsecase) PreviewChannel(ctx context.Context, userID, chatID uuid.UUID) (*models.ChatDetail, error) {
	return m.detail, m.err
}

func (m *mockChatUsecase) SubscribeChannel(ctx context.Context, userID, chatID uuid.UUID) (*models.ChatDetail, error) {
	return m.detail, m.err
}

func TestInitialMessageWindowOptIn(t *testing.T) {
	id := uuid.New()
	for _, tc := range []struct {
		query   string
		status  int
		context bool
	}{
		{"from_unread=true&context=true", 200, true},
		{"from_unread=true", 200, false},
		{"from_unread=true&context=false", 200, false},
		{"context=true", 400, false},
		{"from_unread=true&context=bad", 400, false},
		{"from_unread=true&context=true&before=" + id.String(), 400, false},
		{"from_unread=true&context=true&after=" + id.String(), 400, false},
		{"from_unread=true&context=true&q=search", 400, false},
	} {
		t.Run(tc.query, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/chats/"+id.String()+"/messages?"+tc.query, nil)
			req.SetPathValue("id", id.String())
			req = req.WithContext(middleware.NewAuthContext(req.Context(), uuid.New()))
			rec := httptest.NewRecorder()
			newTestChatDeliveryHttpImpl(&mockChatUsecase{}, &mockBroadcaster{}).HandleGetListMessages(rec, req)
			if rec.Code != tc.status {
				t.Fatalf("status %d, want %d", rec.Code, tc.status)
			}
			var fields map[string]json.RawMessage
			if err := json.Unmarshal(rec.Body.Bytes(), &fields); err != nil {
				t.Fatal(err)
			}
			for _, key := range []string{"context_included", "has_more_older", "has_more_newer"} {
				if _, present := fields[key]; present != tc.context {
					t.Fatalf("unexpected presence of %s: %t", key, present)
				}
			}
			if tc.context && (string(fields["items"]) != "[]" || string(fields["context_included"]) != "true" || string(fields["has_more_newer"]) != "false" || string(fields["has_more_older"]) != "false") {
				t.Fatalf("bad empty window %s", rec.Body)
			}
		})
	}
}
