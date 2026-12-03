package chat

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	httpjson "github.com/go-park-mail-ru/2026_2_se7en/internal/infrastructure/http/json"
	"github.com/go-park-mail-ru/2026_2_se7en/internal/infrastructure/http/middleware"
	"github.com/go-park-mail-ru/2026_2_se7en/internal/messenger/models"
	"github.com/google/uuid"
)

func TestCreateChannel(t *testing.T) {
	userID, chatID := uuid.New(), uuid.New()
	uc := &mockChatUsecase{detail: &models.ChatDetail{
		Chat: &models.Chat{ID: chatID, Type: "channel", Name: "Объявления"},
		Role: "creator",
	}}
	broadcaster := &mockBroadcaster{}
	handler := httpjson.NewJSONDecoder(newTestChatDeliveryHttpImpl(uc, broadcaster).HandleCreateChannel, slog.Default())
	req := httptest.NewRequest(http.MethodPost, "/chats/channels", strings.NewReader(`{"name":"Объявления"}`))
	req = req.WithContext(middleware.NewAuthContext(req.Context(), userID))
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusCreated || uc.userID != userID || uc.messageContent != "Объявления" || !uc.commentsEnabled {
		t.Fatalf("unexpected response %d: %s", rec.Code, rec.Body)
	}
	if !broadcaster.userCalled || broadcaster.userID != userID || broadcaster.event.Type != models.EventChatCreated {
		t.Fatalf("expected creation event for the owner, got %+v", broadcaster)
	}
}

func TestGetMessageCommentsIncludesAuthorAndCursor(t *testing.T) {
	userID, chatID, postID, commentID := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	content := "Хорошая новость"
	uc := &mockChatUsecase{
		messages: []models.Message{{
			ID: commentID, UserID: userID, ChatID: chatID, Content: &content,
			Type: "text", ReplyTo: &models.MessageReplyPreview{ID: postID},
		}},
		members: []models.ChatMember{{UserID: userID, Profile: &models.MemberProfile{
			UserID: userID, Nickname: "vlad", FirstName: "Владимир",
		}}},
	}
	req := httptest.NewRequest(http.MethodGet, "/chats/"+chatID.String()+"/messages/"+postID.String()+"/comments?limit=1&before="+commentID.String(), nil)
	req.SetPathValue("id", chatID.String())
	req.SetPathValue("message_id", postID.String())
	req = req.WithContext(middleware.NewAuthContext(req.Context(), userID))
	rec := httptest.NewRecorder()
	newTestChatDeliveryHttpImpl(uc, &mockBroadcaster{}).HandleGetMessageComments(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("response %d: %s", rec.Code, rec.Body)
	}
	var response ListMessagesResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil {
		t.Fatal(err)
	}
	if len(response.Items) != 1 || response.Items[0].Author == nil || response.Items[0].Author.Nickname != "vlad" {
		t.Fatalf("unexpected comments response: %+v", response)
	}
}

func TestAdvanceChannelRead(t *testing.T) {
	userID, chatID, postID := uuid.New(), uuid.New(), uuid.New()
	for _, tc := range []struct {
		name    string
		changed bool
		err     error
		status  int
	}{
		{name: "advances", changed: true, status: http.StatusNoContent},
		{name: "older position", status: http.StatusNoContent},
		{name: "not a member", err: models.ErrChatNotFound, status: http.StatusNotFound},
		{name: "post outside channel", err: models.ErrMessageNotFound, status: http.StatusNotFound},
	} {
		t.Run(tc.name, func(t *testing.T) {
			uc := &mockChatUsecase{readChanged: tc.changed, err: tc.err}
			broadcaster := &mockBroadcaster{}
			handler := httpjson.NewJSONDecoder(newTestChatDeliveryHttpImpl(uc, broadcaster).HandleAdvanceChannelRead, slog.Default())
			req := httptest.NewRequest(http.MethodPatch, "/chats/"+chatID.String()+"/read", strings.NewReader(`{"message_id":"`+postID.String()+`"}`))
			req.SetPathValue("id", chatID.String())
			req = req.WithContext(middleware.NewAuthContext(req.Context(), userID))
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, req)

			if rec.Code != tc.status || uc.userID != userID || uc.chatID != chatID || uc.targetID != postID {
				t.Fatalf("unexpected response %d: %s", rec.Code, rec.Body)
			}
			if broadcaster.chatCalled || broadcaster.userCalled != tc.changed ||
				(tc.changed && (broadcaster.userID != userID || broadcaster.event.Type != models.EventChatActivity)) {
				t.Fatalf("unexpected read event: %+v", broadcaster)
			}
		})
	}
}
