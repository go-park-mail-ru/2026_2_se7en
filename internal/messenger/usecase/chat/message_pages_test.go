package chat

import (
	"context"
	"errors"
	"log/slog"
	"reflect"
	"slices"
	"testing"

	"github.com/go-park-mail-ru/2026_2_se7en/internal/messenger/models"
	"github.com/google/uuid"
)

type messageTestProfiles struct {
	testUserClient
	lookup func([]uuid.UUID) (map[uuid.UUID]*models.MemberProfile, error)
}

func (p messageTestProfiles) GetProfiles(_ context.Context, ids []uuid.UUID) (map[uuid.UUID]*models.MemberProfile, error) {
	return p.lookup(ids)
}

func TestGlobalMessageSearchKeepsOrderAndNamesDialogs(t *testing.T) {
	ada, missing := uuid.New(), uuid.New()
	group := models.Message{ID: uuid.New(), ChatName: "Study group"}
	repo := &mockChatRepo{messages: []models.Message{
		{ID: uuid.New(), ChatPeerID: &ada},
		group,
		{ID: uuid.New(), ChatPeerID: &missing},
		{ID: uuid.New(), ChatPeerID: &ada},
	}}
	calls := 0
	users := messageTestProfiles{lookup: func(ids []uuid.UUID) (map[uuid.UUID]*models.MemberProfile, error) {
		calls++
		if len(ids) != 2 || !slices.Contains(ids, ada) || !slices.Contains(ids, missing) {
			t.Fatalf("profile lookup for %v", ids)
		}
		surname := "Lovelace"
		return map[uuid.UUID]*models.MemberProfile{ada: {FirstName: "Ada", LastName: &surname}}, nil
	}}
	ids := []uuid.UUID{repo.messages[0].ID, group.ID, repo.messages[2].ID, repo.messages[3].ID}
	want := []string{"Ada Lovelace", "Study group", "Удалённый пользователь", "Ada Lovelace"}
	got, err := NewChatUsecase(repo, users, testFileClient{}, slog.Default()).SearchMessages(t.Context(), uuid.New(), nil, nil, 20, "hello")
	if err != nil || len(got) != len(want) || calls != 1 {
		t.Fatalf("got %d results, %d lookups, err %v", len(got), calls, err)
	}
	for i, m := range got {
		if m.ID != ids[i] || m.ChatName != want[i] {
			t.Errorf("result %d: id=%v name=%q, want %v %q", i, m.ID, m.ChatName, ids[i], want[i])
		}
	}
}

type initialWindowRepo struct {
	*mockChatRepo
	window models.InitialMessageWindow
	read   func(uuid.UUID, uuid.UUID, int)
}

func (r initialWindowRepo) GetInitialMessageWindow(_ context.Context, userID, chatID uuid.UUID, limit int) (models.InitialMessageWindow, error) {
	r.read(userID, chatID, limit)
	return r.window, r.err
}

func TestInitialWindowPreservesUnreadMarkerAndEnrichesReplies(t *testing.T) {
	user, chat, author, unread := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	window := models.InitialMessageWindow{FirstUnreadID: &unread, HasMoreOlder: true, HasMoreNewer: false, Items: []models.Message{
		{ID: unread, ReplyTo: &models.MessageReplyPreview{UserID: author}},
		{ID: uuid.New(), ReplyTo: &models.MessageReplyPreview{UserID: author}},
	}}
	repo := initialWindowRepo{mockChatRepo: &mockChatRepo{}, window: window, read: func(u, c uuid.UUID, limit int) {
		if u != user || c != chat || limit != 17 {
			t.Fatalf("lookup: %s %s %d", u, c, limit)
		}
	}}
	users := messageTestProfiles{lookup: func(ids []uuid.UUID) (map[uuid.UUID]*models.MemberProfile, error) {
		if !slices.Equal(ids, []uuid.UUID{author}) {
			t.Fatalf("reply author lookup %v", ids)
		}
		return map[uuid.UUID]*models.MemberProfile{}, nil
	}}
	uc := NewChatUsecase(repo, users, testFileClient{}, slog.Default())
	got, err := uc.GetInitialMessageWindow(t.Context(), user, chat, 17)
	if err != nil || got.FirstUnreadID == nil || *got.FirstUnreadID != unread || !got.HasMoreOlder || got.HasMoreNewer || len(got.Items) != 2 {
		t.Fatalf("window %+v; err %v", got, err)
	}
	for i, m := range got.Items {
		if m.ID != window.Items[i].ID || m.ReplyTo == nil || m.ReplyTo.Nickname != "Пользователь" {
			t.Fatalf("message %d = %+v", i, m)
		}
	}
	lookupErr := errors.New("profiles unavailable")
	uc.userClient = messageTestProfiles{lookup: func([]uuid.UUID) (map[uuid.UUID]*models.MemberProfile, error) { return nil, lookupErr }}
	got, err = uc.GetInitialMessageWindow(t.Context(), user, chat, 17)
	if !errors.Is(err, lookupErr) || !reflect.DeepEqual(got, models.InitialMessageWindow{}) {
		t.Fatalf("expected no partial page, got %+v, %v", got, err)
	}
}

func TestCommentPageRequiresChannelAndValidCursor(t *testing.T) {
	user, chat, post, cursor := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	reply := models.Message{ID: uuid.New(), ReplyTo: &models.MessageReplyPreview{UserID: uuid.New()}}
	for _, tc := range []struct {
		name, kind string
		exists     bool
		want       error
	}{
		{"dialog", "dialog", true, models.ErrInvalidChatOperation},
		{"unknown cursor", "channel", false, models.ErrMessageNotFound},
		{"channel comments", "channel", true, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo := &mockChatRepo{detail: &models.ChatDetail{Chat: &models.Chat{Type: tc.kind}}, messageExists: tc.exists, messages: []models.Message{reply}}
			got, err := newTestChatUsecase(repo).GetMessageComments(t.Context(), user, chat, post, 15, &cursor)
			if !errors.Is(err, tc.want) {
				t.Fatalf("error %v, want %v", err, tc.want)
			}
			if tc.want != nil {
				if got != nil {
					t.Fatalf("unexpected page %+v", got)
				}
				return
			}
			if len(got) != 1 || got[0].ID != reply.ID || got[0].ReplyTo == nil || got[0].ReplyTo.Nickname != "test-user" {
				t.Fatalf("comments %+v", got)
			}
		})
	}
}
