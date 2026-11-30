package chat

import (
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

	if rec.Code != http.StatusCreated || uc.userID != userID || uc.messageContent != "Объявления" {
		t.Fatalf("unexpected response %d: %s", rec.Code, rec.Body)
	}
	if !broadcaster.userCalled || broadcaster.userID != userID || broadcaster.event.Type != models.EventChatCreated {
		t.Fatalf("expected creation event for the owner, got %+v", broadcaster)
	}
}
