package chat

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/go-park-mail-ru/2026_2_se7en/internal/messenger/models"
	"github.com/google/uuid"
)

type mockChatRepo struct {
	notification       *models.NotificationMessage
	recordViews        func(context.Context, uuid.UUID, uuid.UUID, []uuid.UUID) ([]models.MessageViewsCount, error)
	items              []*models.ChatListItem
	activeIDs          []uuid.UUID
	detail             *models.ChatDetail
	dialogStatus       models.DialogStatus
	dialogID           uuid.UUID
	members            []models.ChatMember
	member             *models.ChatMember
	messages           []models.Message
	updatedMessage     *models.Message
	messageChanged     bool
	updateContent      string
	deleteScope        string
	isMember           bool
	readChanged        bool
	messageExists      bool
	messageAuthor      uuid.UUID
	replyToMessageID   *uuid.UUID
	updateAvatarCalled bool
	authorErr          error
	detailErr          error
	previewErr         error
	err                error
	called             bool
	listCalled         bool
	userID             uuid.UUID
	detailChatID       uuid.UUID
	limit              int
	chatType           string
	readChatID         uuid.UUID
	readMessageID      uuid.UUID
}

func (m *mockChatRepo) RecordMessageViews(ctx context.Context, userID, chatID uuid.UUID, ids []uuid.UUID) ([]models.MessageViewsCount, error) {
	return m.recordViews(ctx, userID, chatID, ids)
}

func (m *mockChatRepo) IsMember(ctx context.Context, userID, chatID uuid.UUID) (*models.ChatMembership, error) {
	m.called = true
	return &models.ChatMembership{IsMember: m.isMember}, m.err
}

func (m *mockChatRepo) GetActiveMemberIDs(context.Context, uuid.UUID) ([]uuid.UUID, error) {
	m.called = true
	return m.activeIDs, m.err
}

func (m *mockChatRepo) GetChatNotificationRecipients(context.Context, uuid.UUID) ([]models.ChatNotificationRecipient, error) {
	return nil, m.err
}

func (m *mockChatRepo) SetChatMuted(context.Context, uuid.UUID, uuid.UUID, bool) error {
	return m.err
}

func (m *mockChatRepo) GetDialogPeerIDs(context.Context, uuid.UUID) ([]uuid.UUID, error) {
	return nil, m.err
}

func (m *mockChatRepo) GetListUserChats(ctx context.Context, userID uuid.UUID, limit int, chatType string, cursorTime *time.Time, cursorID uuid.UUID, _ string, _ []uuid.UUID) ([]*models.ChatListItem, error) {
	m.called = true
	m.userID = userID
	m.limit = limit
	m.chatType = chatType
	return m.items, m.err
}

func (m *mockChatRepo) GetChat(ctx context.Context, userID, chatID uuid.UUID) (*models.ChatDetail, error) {
	m.called = true
	m.detailChatID = chatID
	if m.detailErr != nil {
		return nil, m.detailErr
	}
	return m.detail, m.err
}

func (m *mockChatRepo) CreateChat(ctx context.Context, userID, peerID uuid.UUID) (uuid.UUID, models.DialogStatus, error) {
	m.called = true
	return m.dialogID, m.dialogStatus, m.err
}

func (m *mockChatRepo) HideDialog(ctx context.Context, userID, chatID uuid.UUID) error {
	m.called = true
	return m.err
}

func (m *mockChatRepo) CreateChannel(context.Context, uuid.UUID, string, *string, bool, bool) (*models.ChatDetail, error) {
	return nil, nil
}

func (m *mockChatRepo) AdvanceChannelRead(context.Context, uuid.UUID, uuid.UUID, uuid.UUID) (bool, error) {
	return false, nil
}

func (m *mockChatRepo) CreateGroup(ctx context.Context, userID uuid.UUID, name string, description *string, members []uuid.UUID) (*models.ChatDetail, error) {
	m.called = true
	return m.detail, m.err
}

func (m *mockChatRepo) UpdateGroup(ctx context.Context, userID, chatID uuid.UUID, name, description *string, setDescription bool, public, commentsEnabled *bool) (*models.ChatDetail, error) {
	m.called = true
	return m.detail, m.err
}

func (m *mockChatRepo) UpdateGroupAvatar(context.Context, uuid.UUID, uuid.UUID, uuid.UUID) (*models.ChatDetail, *uuid.UUID, error) {
	m.called = true
	m.updateAvatarCalled = true
	return m.detail, nil, m.err
}

func (m *mockChatRepo) DeleteChat(ctx context.Context, userID, chatID uuid.UUID) error {
	m.called = true
	return m.err
}

func (m *mockChatRepo) GetListMembers(ctx context.Context, userID, chatID uuid.UUID) ([]models.ChatMember, error) {
	m.called = true
	m.listCalled = true
	return m.members, m.err
}

func (m *mockChatRepo) AddMember(ctx context.Context, userID, chatID, newUserID uuid.UUID) (*models.ChatMember, error) {
	m.called = true
	return m.member, m.err
}

func (m *mockChatRepo) UpdateMemberRole(ctx context.Context, userID, chatID, targetID uuid.UUID, role string) (*models.ChatMember, error) {
	m.called = true
	return m.member, m.err
}

func (m *mockChatRepo) ChangeGroupCreator(context.Context, uuid.UUID, uuid.UUID, uuid.UUID, bool) error {
	m.called = true
	return m.err
}

func (m *mockChatRepo) RemoveMember(ctx context.Context, userID, chatID, targetID uuid.UUID) error {
	m.called = true
	return m.err
}

func (m *mockChatRepo) MessageExists(ctx context.Context, chatID, messageID uuid.UUID) (bool, error) {
	m.called = true
	return m.messageExists, m.err
}

func (m *mockChatRepo) SearchMessages(context.Context, uuid.UUID, *uuid.UUID, *uuid.UUID, int, string) ([]models.Message, error) {
	return m.messages, m.err
}

func (m *mockChatRepo) GetInitialMessageWindow(ctx context.Context, userID, chatID uuid.UUID, limit int) (models.InitialMessageWindow, error) {
	return models.InitialMessageWindow{}, nil
}

func (m *mockChatRepo) GetForwardMessages(context.Context, uuid.UUID, uuid.UUID, int, *uuid.UUID) ([]models.Message, error) {
	return m.messages, m.err
}

func (m *mockChatRepo) GetNotificationMessage(context.Context, uuid.UUID, uuid.UUID, uuid.UUID) (*models.NotificationMessage, error) {
	return m.notification, m.err
}

func (m *mockChatRepo) GetListMessages(ctx context.Context, userID, chatID uuid.UUID, limit int, before *uuid.UUID) ([]models.Message, error) {
	m.called = true
	m.listCalled = true
	return m.messages, m.err
}

func (m *mockChatRepo) GetMessageComments(context.Context, uuid.UUID, uuid.UUID, uuid.UUID, int, *uuid.UUID) ([]models.Message, error) {
	m.called = true
	return m.messages, m.err
}

func (m *mockChatRepo) CreateMessage(ctx context.Context, userID, chatID uuid.UUID, replyToMessageID, stickerID *uuid.UUID, content *string, messageType string) (*models.Message, error) {
	m.called = true
	m.replyToMessageID = replyToMessageID
	if len(m.messages) > 0 {
		return &m.messages[0], m.err
	} else {
		return nil, m.err
	}
}

func (m *mockChatRepo) UpdateMessage(_ context.Context, userID, chatID, messageID uuid.UUID, content string) (*models.Message, bool, error) {
	m.called = true
	m.userID = userID
	m.detailChatID = chatID
	m.updateContent = content
	return m.updatedMessage, m.messageChanged, m.err
}

func (m *mockChatRepo) DeleteMessage(_ context.Context, userID, chatID, messageID uuid.UUID, scope string) (*models.Message, bool, error) {
	m.called = true
	m.userID = userID
	m.detailChatID = chatID
	m.deleteScope = scope
	return m.updatedMessage, m.messageChanged, m.err
}

func (m *mockChatRepo) MarkMessageRead(ctx context.Context, userID, chatID, messageID uuid.UUID) (bool, error) {
	m.called = true
	m.userID = userID
	m.readChatID = chatID
	m.readMessageID = messageID
	return m.readChanged, m.err
}

func (m *mockChatRepo) GetMessageAuthor(ctx context.Context, chatID, messageID uuid.UUID) (uuid.UUID, error) {
	m.called = true
	return m.messageAuthor, m.authorErr
}

func newTestChatUsecase(repo *mockChatRepo) *ChatUsecaseImpl {
	return NewChatUsecase(repo, testUserClient{}, testFileClient{}, slog.Default())
}

type testUserClient struct{}

func (testUserClient) GetProfiles(_ context.Context, ids []uuid.UUID) (map[uuid.UUID]*models.MemberProfile, error) {
	profiles := make(map[uuid.UUID]*models.MemberProfile, len(ids))
	for _, id := range ids {
		profiles[id] = &models.MemberProfile{ID: id, UserID: id, Nickname: "test-user"}
	}
	return profiles, nil
}

func (testUserClient) FilterIDByQuery(_ context.Context, ids []uuid.UUID, _ string) ([]uuid.UUID, error) {
	return ids, nil
}

type testFileClient struct {
	err error
}

func (c testFileClient) UploadAvatar(_ context.Context, upload *models.FileUpload) (*models.File, error) {
	if c.err != nil {
		return nil, c.err
	}
	if upload == nil || upload.Reader == nil {
		return nil, errors.New("invalid upload")
	}
	return &models.File{ID: uuid.New(), URL: "/uploads/avatars/avatar.png", Filename: "avatar.png", Type: upload.ContentType}, nil
}

func (testFileClient) GetAvatarContent(context.Context, uuid.UUID) (*models.AvatarContent, error) {
	return nil, nil
}

func (testFileClient) GetFiles(_ context.Context, ids []uuid.UUID) (map[uuid.UUID]*models.File, error) {
	files := make(map[uuid.UUID]*models.File, len(ids))
	for _, id := range ids {
		files[id] = &models.File{ID: id, URL: "/uploads/test.png"}
	}
	return files, nil
}

func (testFileClient) DeleteFile(context.Context, uuid.UUID) error { return nil }

func TestChatUsecase_MarkMessageReadReturnsTransition(t *testing.T) {
	userID, chatID, messageID := uuid.New(), uuid.New(), uuid.New()
	repo := &mockChatRepo{readChanged: true}
	changed, err := newTestChatUsecase(repo).MarkMessageRead(context.Background(), userID, chatID, messageID)
	if err != nil || !changed || !repo.called {
		t.Fatalf("changed = %t, err = %v, called = %t", changed, err, repo.called)
	}
	if repo.userID != userID || repo.readChatID != chatID || repo.readMessageID != messageID {
		t.Fatalf("repository received wrong IDs: user=%s chat=%s message=%s", repo.userID, repo.readChatID, repo.readMessageID)
	}
}

func TestChatUsecase_MarkMessageReadUnchanged(t *testing.T) {
	userID, chatID, messageID, peerID := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	tests := []struct {
		name      string
		authorID  uuid.UUID
		authorErr error
		wantErr   error
	}{
		{name: "already read", authorID: peerID},
		{name: "own message", authorID: userID, wantErr: models.ErrInvalidChatOperation},
		{name: "missing message", authorErr: models.ErrMessageNotFound, wantErr: models.ErrMessageNotFound},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			repo := &mockChatRepo{messageAuthor: tc.authorID, authorErr: tc.authorErr}
			changed, err := newTestChatUsecase(repo).MarkMessageRead(context.Background(), userID, chatID, messageID)
			if changed || !errors.Is(err, tc.wantErr) {
				t.Fatalf("changed = %t, err = %v, want %v", changed, err, tc.wantErr)
			}
		})
	}
}

func TestChatUsecase_GetListMessagesChecksMembershipAndCursor(t *testing.T) {
	userID, chatID, cursor := uuid.New(), uuid.New(), uuid.New()
	for _, tc := range []struct {
		name    string
		repo    *mockChatRepo
		wantErr error
	}{
		{name: "neither member nor public channel", repo: &mockChatRepo{detailErr: models.ErrChatNotFound, previewErr: models.ErrChatNotFound}, wantErr: models.ErrChatNotFound},
		{name: "public channel with missing cursor", repo: &mockChatRepo{detailErr: models.ErrChatNotFound}, wantErr: models.ErrMessageNotFound},
		{name: "cursor not in chat", repo: &mockChatRepo{}, wantErr: models.ErrMessageNotFound},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := newTestChatUsecase(tc.repo).GetListMessages(context.Background(), userID, chatID, 20, &cursor)
			if !errors.Is(err, tc.wantErr) || tc.repo.listCalled {
				t.Fatalf("err = %v, want %v, list called = %t", err, tc.wantErr, tc.repo.listCalled)
			}
		})
	}
}

func TestChatUsecase_RecordMessageViewsRespectsChannelAccess(t *testing.T) {
	userID, chatID, messageID := uuid.New(), uuid.New(), uuid.New()
	ids := []uuid.UUID{messageID}
	databaseFailure := errors.New("database unavailable")
	for _, tc := range []struct {
		name       string
		detailErr  error
		previewErr error
		input      []uuid.UUID
		wantErr    error
		wantRecord bool
	}{
		{name: "member", input: ids, wantRecord: true},
		{name: "public preview", detailErr: models.ErrChatNotFound, input: ids, wantRecord: true},
		{name: "private channel", detailErr: models.ErrChatNotFound, previewErr: models.ErrChatNotFound, input: ids, wantErr: models.ErrChatNotFound},
		{name: "lookup failure", detailErr: databaseFailure, input: ids, wantErr: databaseFailure},
		{name: "empty request", detailErr: databaseFailure},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo := &mockChatRepo{detailErr: tc.detailErr, previewErr: tc.previewErr}
			recorded := false
			want := []models.MessageViewsCount{{MessageID: messageID, ViewsCount: 2, Changed: true}}
			repo.recordViews = func(_ context.Context, user, chat uuid.UUID, messages []uuid.UUID) ([]models.MessageViewsCount, error) {
				recorded = true
				if user != userID || chat != chatID || !slices.Equal(messages, ids) {
					t.Fatalf("record called with %v, %v, %v", user, chat, messages)
				}
				return want, nil
			}
			result, err := newTestChatUsecase(repo).RecordMessageViews(t.Context(), userID, chatID, tc.input)
			if !errors.Is(err, tc.wantErr) || recorded != tc.wantRecord {
				t.Fatalf("recorded = %t, error = %v, want %t and %v", recorded, err, tc.wantRecord, tc.wantErr)
			}
			if tc.wantRecord && !slices.Equal(result, want) {
				t.Fatalf("result = %+v, want %+v", result, want)
			}
			if !tc.wantRecord && len(result) != 0 {
				t.Fatalf("unexpected result %+v", result)
			}
		})
	}
}

func TestChatUsecase_GetListMembersRejectsNonMember(t *testing.T) {
	repo := &mockChatRepo{detailErr: models.ErrChatNotFound, members: []models.ChatMember{{UserID: uuid.New()}}}
	_, err := newTestChatUsecase(repo).GetListMembers(context.Background(), uuid.New(), uuid.New())
	if !errors.Is(err, models.ErrChatNotFound) || repo.listCalled {
		t.Fatalf("err = %v, list called = %t", err, repo.listCalled)
	}
}

func TestChatUsecase_CreateDialogLoadsDetail(t *testing.T) {
	userID, peerID, chatID := uuid.New(), uuid.New(), uuid.New()
	detail := &models.ChatDetail{Chat: &models.Chat{ID: chatID, Type: "dialog"}}
	repo := &mockChatRepo{dialogID: chatID, dialogStatus: models.DialogCreated, detail: detail}
	got, status, err := newTestChatUsecase(repo).CreateDialog(context.Background(), userID, peerID)
	if err != nil || got != detail || status != models.DialogCreated || repo.detailChatID != chatID {
		t.Fatalf("detail = %+v, status = %v, err = %v, fetched chat = %s", got, status, err, repo.detailChatID)
	}
}

func TestChatUsecase_ValidGroupAndMessagesReachRepository(t *testing.T) {
	userID, chatID, peerID := uuid.New(), uuid.New(), uuid.New()
	name := strings.Repeat("я", 100)
	description := strings.Repeat("я", 500)
	repo := &mockChatRepo{messageExists: true, detail: &models.ChatDetail{Chat: &models.Chat{Type: "group"}}}
	uc := newTestChatUsecase(repo)

	if _, err := uc.CreateGroup(context.Background(), userID, name, &description, []uuid.UUID{peerID}); err != nil || !repo.called {
		t.Fatalf("valid group was not forwarded: err=%v, called=%v", err, repo.called)
	}
	repo.called = false
	if _, err := uc.UpdateGroup(context.Background(), userID, chatID, nil, nil, true, nil, nil); err != nil || !repo.called {
		t.Fatalf("clearing description was not forwarded: err=%v, called=%v", err, repo.called)
	}
	repo.called = false
	if _, err := uc.GetListMessages(context.Background(), userID, chatID, 50, &peerID); err != nil || !repo.called {
		t.Fatalf("valid message page was not forwarded: err=%v, called=%v", err, repo.called)
	}
}

func TestChatUsecase_AddMemberReturnsCreatedMember(t *testing.T) {
	for _, tc := range []struct {
		chatType string
		role     string
	}{
		{chatType: "group", role: "admin"},
		{chatType: "channel", role: "creator"},
	} {
		t.Run(tc.chatType, func(t *testing.T) {
			userID, chatID, newUserID := uuid.New(), uuid.New(), uuid.New()
			want := &models.ChatMember{UserID: newUserID, Role: "member"}
			repo := &mockChatRepo{member: want, detail: &models.ChatDetail{
				Chat: &models.Chat{Type: tc.chatType},
				Role: tc.role,
			}}

			got, err := newTestChatUsecase(repo).AddMember(context.Background(), userID, chatID, newUserID)
			if err != nil || got != want || !repo.called {
				t.Fatalf("member = %+v, err = %v, repository called = %v", got, err, repo.called)
			}
		})
	}
}

func TestChatUsecase_GetListUserChats_Success(t *testing.T) {
	userID := uuid.New()
	chatID := uuid.New()
	msgID := uuid.New()
	msgContent := "Hello world"

	mockRepo := &mockChatRepo{
		items: []*models.ChatListItem{
			{
				Chat: &models.Chat{
					ID:           chatID,
					Name:         "Test Chat",
					Type:         "dialog",
					MembersCount: 2,
				},
				LastMessage: &models.MessagePreview{
					ID:      msgID,
					Content: &msgContent,
					Type:    "text",
				},
			},
		},
	}

	uc := newTestChatUsecase(mockRepo)

	items, err := uc.GetListUserChats(context.Background(), userID, 10, "dialog", nil, uuid.Nil, "")

	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if !mockRepo.called {
		t.Fatal("expected repository to be called")
	}
	if len(items) != 1 || items[0].Chat.Name != "Test Chat" {
		t.Errorf("unexpected items returned: %+v", items)
	}
	if items[0].LastMessage.Content == nil || *items[0].LastMessage.Content != "Hello world" {
		t.Errorf("unexpected message content")
	}
}

func TestChatUsecase_UpdateMessageRejectsBlankAndOversizedContent(t *testing.T) {
	for _, content := range []string{"", " \t\n ", strings.Repeat("я", 4097)} {
		repo := &mockChatRepo{}
		_, _, err := newTestChatUsecase(repo).UpdateMessage(context.Background(), uuid.New(), uuid.New(), uuid.New(), content)
		if !errors.Is(err, models.ErrMessageContentInvalid) || repo.called {
			t.Fatalf("content length=%d err=%v repo called=%t", len(content), err, repo.called)
		}
	}
}

func TestChatUsecase_UpdateMessageAndDeleteScopesReachRepository(t *testing.T) {
	userID, chatID, messageID := uuid.New(), uuid.New(), uuid.New()
	repo := &mockChatRepo{
		updatedMessage: &models.Message{ID: messageID, UserID: userID, ChatID: chatID},
	}
	uc := newTestChatUsecase(repo)

	got, changed, err := uc.UpdateMessage(context.Background(), userID, chatID, messageID, "new text")
	if err != nil || changed || got != repo.updatedMessage || repo.updateContent != "new text" {
		t.Fatalf("message=%+v changed=%t err=%v content=%q", got, changed, err, repo.updateContent)
	}

	for _, scope := range []string{models.MessageDeleteScopeMe, models.MessageDeleteScopeEveryone} {
		repo.called = false
		if _, _, err := uc.DeleteMessage(context.Background(), userID, chatID, messageID, scope); err != nil || !repo.called || repo.deleteScope != scope {
			t.Fatalf("scope=%q err=%v repo called=%t forwarded=%q", scope, err, repo.called, repo.deleteScope)
		}
	}

	repo.called = false
	if _, _, err := uc.DeleteMessage(context.Background(), userID, chatID, messageID, "all"); !errors.Is(err, models.ErrInvalidChatOperation) || repo.called {
		t.Fatalf("invalid scope err=%v repo called=%t", err, repo.called)
	}
}

func TestChatUsecase_UpdateMessageAcceptsMaximumRuneCount(t *testing.T) {
	content := strings.Repeat("я", 4096)
	repo := &mockChatRepo{updatedMessage: &models.Message{Content: &content}, messageChanged: true}

	got, changed, err := newTestChatUsecase(repo).UpdateMessage(
		context.Background(), uuid.New(), uuid.New(), uuid.New(), content,
	)
	if err != nil || !changed || got != repo.updatedMessage || repo.updateContent != content {
		t.Fatalf("message=%+v changed=%t err=%v forwarded content length=%d", got, changed, err, len(repo.updateContent))
	}
}

func TestChatUsecase_DeleteMessagePropagatesRepositoryError(t *testing.T) {
	want := errors.New("delete failed")
	repo := &mockChatRepo{err: want}

	message, changed, err := newTestChatUsecase(repo).DeleteMessage(
		context.Background(), uuid.New(), uuid.New(), uuid.New(), models.MessageDeleteScopeEveryone,
	)
	if !errors.Is(err, want) || changed || message != nil || !repo.called {
		t.Fatalf("message=%+v changed=%t err=%v repo called=%t", message, changed, err, repo.called)
	}
}

func TestChatUsecase_GetListUserChats_NilToEmptySlice(t *testing.T) {
	mockRepo := &mockChatRepo{items: nil}
	uc := newTestChatUsecase(mockRepo)

	items, err := uc.GetListUserChats(context.Background(), uuid.New(), 10, "", nil, uuid.Nil, "")

	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if items == nil {
		t.Fatal("expected empty slice, got nil")
	}
	if len(items) != 0 {
		t.Errorf("expected empty slice, got length %d", len(items))
	}
}

func TestChatUsecase_GetListUserChats_Error(t *testing.T) {
	dbErr := errors.New("database connection failed")
	mockRepo := &mockChatRepo{err: dbErr}
	uc := newTestChatUsecase(mockRepo)

	items, err := uc.GetListUserChats(context.Background(), uuid.New(), 10, "", nil, uuid.Nil, "")

	if err == nil || err.Error() != "database connection failed" {
		t.Errorf("expected db error, got %v", err)
	}
	if items != nil {
		t.Errorf("expected nil items on error, got %+v", items)
	}
}

func TestChatUsecase_DelegatesChatAndGroupOperations(t *testing.T) {
	ctx := context.Background()
	userID, chatID, peerID := uuid.New(), uuid.New(), uuid.New()
	repo := &mockChatRepo{
		isMember:  true,
		activeIDs: []uuid.UUID{userID, peerID},
		detail:    &models.ChatDetail{Chat: &models.Chat{ID: chatID, Type: "group"}, Role: "creator"},
		member:    &models.ChatMember{UserID: peerID},
	}
	uc := newTestChatUsecase(repo)

	membership, err := uc.IsMember(ctx, userID, chatID)
	if err != nil || membership == nil || !membership.IsMember {
		t.Fatalf("IsMember = %+v, %v", membership, err)
	}
	ids, err := uc.GetActiveMemberIDs(ctx, chatID)
	if err != nil || len(ids) != 2 {
		t.Fatalf("GetActiveMemberIDs = %v, %v", ids, err)
	}
	detail, err := uc.GetChatDetail(ctx, userID, chatID)
	if err != nil || detail != repo.detail {
		t.Fatalf("GetChatDetail = %v, %v", detail, err)
	}
	if err := uc.DeleteChat(ctx, userID, chatID); err != nil {
		t.Fatalf("DeleteChat: %v", err)
	}
	if err := uc.HideDialog(ctx, userID, chatID); err != nil {
		t.Fatalf("HideDialog: %v", err)
	}
	members, err := uc.GetListMembers(ctx, userID, chatID)
	if err != nil || len(members) != 0 || !repo.listCalled {
		t.Fatalf("GetListMembers = %v, %v", members, err)
	}
	member, err := uc.UpdateMemberRole(ctx, userID, chatID, peerID, "admin")
	if err != nil || member != repo.member {
		t.Fatalf("UpdateMemberRole = %v, %v", member, err)
	}
	if err := uc.RemoveMember(ctx, userID, chatID, peerID); err != nil {
		t.Fatalf("RemoveMember: %v", err)
	}
	content := "hi"
	repo.messages = []models.Message{{ID: uuid.New(), Content: &content}}
	message, err := uc.CreateMessage(ctx, userID, chatID, nil, nil, &content, "text")
	if err != nil || message == nil || message.Content == nil || *message.Content != content {
		t.Fatalf("CreateMessage = %v, %v", message, err)
	}
}

func TestChatUsecase_CreateDialogAndGetListMembersPropagateRepositoryErrors(t *testing.T) {
	want := errors.New("repo failed")
	userID, peerID, chatID := uuid.New(), uuid.New(), uuid.New()
	t.Run("create dialog", func(t *testing.T) {
		repo := &mockChatRepo{err: want}
		detail, status, err := newTestChatUsecase(repo).CreateDialog(context.Background(), userID, peerID)
		if detail != nil || status != models.DialogExisting || !errors.Is(err, want) {
			t.Fatalf("got %v, %v, %v", detail, status, err)
		}
	})
	t.Run("fetch dialog detail", func(t *testing.T) {
		repo := &mockChatRepo{dialogID: chatID, detailErr: want}
		detail, status, err := newTestChatUsecase(repo).CreateDialog(context.Background(), userID, peerID)
		if detail != nil || status != models.DialogExisting || !errors.Is(err, want) {
			t.Fatalf("got %v, %v, %v", detail, status, err)
		}
	})
	t.Run("list members", func(t *testing.T) {
		repo := &mockChatRepo{detailErr: want}
		members, err := newTestChatUsecase(repo).GetListMembers(context.Background(), userID, chatID)
		if members != nil || !errors.Is(err, want) || repo.listCalled {
			t.Fatalf("got %v, %v, list called=%t", members, err, repo.listCalled)
		}
	})
}

func TestChatUsecase_CreateMessagePropagatesRepositoryError(t *testing.T) {
	want := errors.New("write failed")
	repo := &mockChatRepo{err: want}
	message, err := newTestChatUsecase(repo).CreateMessage(context.Background(), uuid.New(), uuid.New(), nil, nil, nil, "text")
	if message != nil || !errors.Is(err, want) {
		t.Fatalf("message = %v, err = %v", message, err)
	}
}

func TestChatUsecase_CreateMessageEnrichesReplyPreview(t *testing.T) {
	replyID, authorID := uuid.New(), uuid.New()
	repo := &mockChatRepo{messages: []models.Message{{
		ReplyTo: &models.MessageReplyPreview{ID: replyID, UserID: authorID},
	}}}

	message, err := newTestChatUsecase(repo).CreateMessage(
		context.Background(), uuid.New(), uuid.New(), &replyID, nil, nil, "text",
	)
	if err != nil || message == nil || repo.replyToMessageID == nil ||
		*repo.replyToMessageID != replyID || message.ReplyTo == nil ||
		message.ReplyTo.ID != replyID || message.ReplyTo.Nickname != "test-user" {
		t.Fatalf("message=%+v forwarded reply=%v err=%v", message, repo.replyToMessageID, err)
	}
}

func TestChatUsecase_GetListMessagesEnrichesReplyPreviews(t *testing.T) {
	replyID, authorID := uuid.New(), uuid.New()
	repo := &mockChatRepo{
		messages: []models.Message{{
			ReplyTo: &models.MessageReplyPreview{ID: replyID, UserID: authorID},
		}},
	}

	messages, err := newTestChatUsecase(repo).GetListMessages(context.Background(), uuid.New(), uuid.New(), 20, nil)
	if err != nil || len(messages) != 1 || messages[0].ReplyTo == nil ||
		messages[0].ReplyTo.Nickname != "test-user" {
		t.Fatalf("messages=%+v err=%v", messages, err)
	}
}

func TestChatUsecase_UploadGroupAvatar(t *testing.T) {
	t.Run("saves and attaches avatar", func(t *testing.T) {
		repo := &mockChatRepo{detail: &models.ChatDetail{Chat: &models.Chat{ID: uuid.New(), Type: "group"}, Role: "creator"}}
		upload := &models.FileUpload{Reader: io.NopCloser(strings.NewReader("image")), Filename: "a.png", Size: 5, ContentType: "image/png"}
		got, err := newTestChatUsecase(repo).UploadGroupAvatar(context.Background(), uuid.New(), uuid.New(), upload)
		if err != nil || got != repo.detail || !repo.called || repo.detail.IconURL == nil {
			t.Fatalf("detail = %v, err = %v, called = %t", got, err, repo.called)
		}
	})
	t.Run("propagates media service error", func(t *testing.T) {
		repo := &mockChatRepo{detail: &models.ChatDetail{Chat: &models.Chat{Type: "group"}, Role: "creator"}}
		wantErr := errors.New("media service failed")
		uc := NewChatUsecase(repo, testUserClient{}, testFileClient{err: wantErr}, slog.Default())
		got, err := uc.UploadGroupAvatar(context.Background(), uuid.New(), uuid.New(), &models.FileUpload{Reader: strings.NewReader("x"), Size: 1, ContentType: "text/plain"})
		if !errors.Is(err, wantErr) || got != nil || repo.updateAvatarCalled {
			t.Fatalf("detail = %v, err = %v, called = %t", got, err, repo.called)
		}
	})
}

func (m *mockChatRepo) PreviewChannel(ctx context.Context, userID, chatID uuid.UUID) (*models.ChatDetail, error) {
	return m.detail, m.previewErr
}

func (m *mockChatRepo) SubscribeChannel(ctx context.Context, userID, chatID uuid.UUID) (*models.ChatDetail, error) {
	return nil, nil
}

func TestNotificationPreview(t *testing.T) {
	author, userID, chatID, messageID := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	long, short, channel := strings.Repeat("ё", 150), "первая\n строка", "Объявления"
	icon := uuid.New()
	for _, tc := range []struct {
		name, title, body string
		m                 models.NotificationMessage
	}{
		{"text", "test-user", "первая строка", models.NotificationMessage{Type: "text", Content: &short, AuthorID: author}},
		{"bounded Unicode", "test-user", strings.Repeat("ё", 139) + "…", models.NotificationMessage{Type: "text", Content: &long, AuthorID: author}},
		{"sticker", "test-user", "Стикер", models.NotificationMessage{Type: "sticker", AuthorID: author}},
		{"unlabelled file", "test-user", "Вложение", models.NotificationMessage{Type: "attachment", AuthorID: author}},
		{"channel", channel, "первая строка", models.NotificationMessage{Type: "text", Content: &short, ChannelName: &channel, ChannelIconID: &icon}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			uc := newTestChatUsecase(&mockChatRepo{notification: &tc.m})
			if tc.m.ChannelName != nil {
				uc.userClient = nil
			}
			got, err := uc.GetNotificationPreview(t.Context(), userID, chatID, messageID)
			if err != nil || got.Title != tc.title || got.Body != tc.body {
				t.Fatalf("preview = %+v, err = %v", got, err)
			}
			if tc.m.ChannelName != nil && (got.AvatarURL == nil || *got.AvatarURL != "/api/v1/chats/"+chatID.String()+"/avatar?v="+icon.String()) {
				t.Fatalf("channel avatar = %v", got.AvatarURL)
			}
		})
	}
	uc := newTestChatUsecase(&mockChatRepo{err: models.ErrMessageNotFound})
	uc.userClient = nil
	if _, err := uc.GetNotificationPreview(t.Context(), userID, chatID, messageID); !errors.Is(err, models.ErrMessageNotFound) {
		t.Fatalf("denied = %v", err)
	}
}
