package chat

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"testing"
	"time"

	"github.com/go-park-mail-ru/2026_2_se7en/internal/messenger/models"
	"github.com/google/uuid"
)

type listTestRepo struct {
	*mockChatRepo
	peers      func(context.Context, uuid.UUID) ([]uuid.UUID, error)
	list       func(context.Context, uuid.UUID, int, string, *time.Time, uuid.UUID, string, []uuid.UUID) ([]*models.ChatListItem, error)
	recipients func(context.Context, uuid.UUID) ([]models.ChatNotificationRecipient, error)
}

func (r listTestRepo) GetDialogPeerIDs(ctx context.Context, userID uuid.UUID) ([]uuid.UUID, error) {
	return r.peers(ctx, userID)
}
func (r listTestRepo) GetListUserChats(ctx context.Context, userID uuid.UUID, limit int, kind string, cursor *time.Time, cursorID uuid.UUID, search string, matches []uuid.UUID) ([]*models.ChatListItem, error) {
	return r.list(ctx, userID, limit, kind, cursor, cursorID, search, matches)
}
func (r listTestRepo) GetChatNotificationRecipients(ctx context.Context, chatID uuid.UUID) ([]models.ChatNotificationRecipient, error) {
	return r.recipients(ctx, chatID)
}

type listTestUsers struct {
	profiles func(context.Context, []uuid.UUID) (map[uuid.UUID]*models.MemberProfile, error)
	filter   func(context.Context, []uuid.UUID, string) ([]uuid.UUID, error)
}

func (c listTestUsers) GetProfiles(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]*models.MemberProfile, error) {
	return c.profiles(ctx, ids)
}
func (c listTestUsers) FilterIDByQuery(ctx context.Context, ids []uuid.UUID, query string) ([]uuid.UUID, error) {
	return c.filter(ctx, ids, query)
}

func TestChatListSearchBatchesAndDecorates(t *testing.T) {
	userID, cursorID := uuid.New(), uuid.New()
	cursor := time.Now()
	peers := make([]uuid.UUID, 205)
	for i := range peers {
		peers[i] = uuid.New()
	}
	first, second := peers[0], peers[100]
	lastName := "Петров"
	items := []*models.ChatListItem{
		{Chat: &models.Chat{Type: "dialog"}, PeerID: &first},
		{Chat: &models.Chat{Type: "group", Name: "Группа"}},
		{Chat: &models.Chat{Type: "dialog"}, PeerID: &second},
		{Chat: &models.Chat{Type: "dialog"}, PeerID: &first},
		nil,
	}
	peerCalls, batchCalls, listCalls, profileCalls := 0, 0, 0, 0
	repo := listTestRepo{
		peers: func(_ context.Context, got uuid.UUID) ([]uuid.UUID, error) {
			peerCalls++
			if got != userID {
				t.Fatalf("peer owner = %v", got)
			}
			return peers, nil
		},
		list: func(_ context.Context, user uuid.UUID, limit int, kind string, at *time.Time, id uuid.UUID, query string, matches []uuid.UUID) ([]*models.ChatListItem, error) {
			listCalls++
			if user != userID || limit != 20 || kind != "dialog" || at != &cursor || id != cursorID || query != "Пет" || !slices.Equal(matches, []uuid.UUID{first, second, peers[200]}) {
				t.Fatalf("list arguments: %v %d %q %v %v %q %v", user, limit, kind, at, id, query, matches)
			}
			return items, nil
		},
	}
	client := listTestUsers{
		filter: func(_ context.Context, ids []uuid.UUID, query string) ([]uuid.UUID, error) {
			start := batchCalls * 100
			end := min(start+100, len(peers))
			if start >= len(peers) || !slices.Equal(ids, peers[start:end]) || query != "Пет" {
				t.Fatalf("incorrect batch %d: %v (%s)", batchCalls, ids, query)
			}
			batchCalls++
			return ids[:1], nil
		},
		profiles: func(_ context.Context, ids []uuid.UUID) (map[uuid.UUID]*models.MemberProfile, error) {
			profileCalls++
			if !slices.Equal(ids, []uuid.UUID{first, second}) {
				t.Fatalf("profile ids = %v", ids)
			}
			return map[uuid.UUID]*models.MemberProfile{first: {FirstName: "Пётр", LastName: &lastName}}, nil
		},
	}
	uc := NewChatUsecase(repo, client, testFileClient{}, slog.Default())
	got, err := uc.GetListUserChats(t.Context(), userID, 20, "dialog", &cursor, cursorID, "Пет")
	if err != nil || len(got) != len(items) || peerCalls != 1 || batchCalls != 3 || listCalls != 1 || profileCalls != 1 {
		t.Fatalf("items=%v err=%v calls=%d/%d/%d/%d", got, err, peerCalls, batchCalls, listCalls, profileCalls)
	}
	for i, want := range []string{"Пётр Петров", "Группа", "Удалённый пользователь", "Пётр Петров"} {
		if got[i].Chat.Name != want {
			t.Fatalf("item %d name = %q, want %q", i, got[i].Chat.Name, want)
		}
	}
	if got[4] != nil {
		t.Fatalf("unexpected replacement of absent item: %v", got[4])
	}
}

func TestChatListFailuresAndGroupSearch(t *testing.T) {
	remoteErr := errors.New("service unavailable")
	id := uuid.New()
	for _, tc := range []struct {
		stage   string
		wantErr error
	}{
		{"peers", remoteErr}, {"filter", remoteErr}, {"profiles", remoteErr}, {"group", nil},
	} {
		t.Run(tc.stage, func(t *testing.T) {
			repo := listTestRepo{
				peers: func(_ context.Context, _ uuid.UUID) ([]uuid.UUID, error) {
					if tc.stage == "group" {
						t.Fatal("group search looked up dialog peers")
					}
					if tc.stage == "peers" {
						return nil, remoteErr
					}
					return []uuid.UUID{id}, nil
				},
				list: func(_ context.Context, _ uuid.UUID, _ int, kind string, _ *time.Time, _ uuid.UUID, query string, matches []uuid.UUID) ([]*models.ChatListItem, error) {
					if tc.stage == "peers" || tc.stage == "filter" {
						t.Fatal("list called after failed search")
					}
					if tc.stage == "group" && (kind != "group" || query != "group search" || len(matches) != 0) {
						t.Fatalf("invalid group query: %q %q %v", kind, query, matches)
					}
					return []*models.ChatListItem{{Chat: &models.Chat{Type: "group", Name: "group search"}}}, nil
				},
			}
			client := listTestUsers{
				filter: func(_ context.Context, _ []uuid.UUID, _ string) ([]uuid.UUID, error) {
					if tc.stage == "group" || tc.stage == "peers" {
						t.Fatal("unexpected filtering")
					}
					if tc.stage == "filter" {
						return nil, remoteErr
					}
					return []uuid.UUID{id}, nil
				},
				profiles: func(_ context.Context, _ []uuid.UUID) (map[uuid.UUID]*models.MemberProfile, error) {
					if tc.stage == "peers" || tc.stage == "filter" {
						t.Fatal("profiles called after failed search")
					}
					if tc.stage == "profiles" {
						return nil, remoteErr
					}
					return nil, nil
				},
			}
			kind, query := "", "test"
			if tc.stage == "group" {
				kind, query = "group", "group search"
			}
			got, err := NewChatUsecase(repo, client, testFileClient{}, slog.Default()).GetListUserChats(t.Context(), uuid.New(), 20, kind, nil, uuid.Nil, query)
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("err = %v, want %v", err, tc.wantErr)
			}
			if tc.wantErr != nil && got != nil {
				t.Fatalf("partial results on error: %v", got)
			}
			if tc.wantErr == nil && (len(got) != 1 || got[0].Chat.Name != "group search") {
				t.Fatalf("unexpected groups: %v", got)
			}
		})
	}
}

func TestChatDetailDialogLookup(t *testing.T) {
	user, chat, peer := uuid.New(), uuid.New(), uuid.New()
	lookupErr := errors.New("profile lookup failed")
	for _, tc := range []struct {
		name                string
		detail              *models.ChatDetail
		repoErr, profileErr error
		want                string
		profile             *models.MemberProfile
	}{
		{name: "repository denied", repoErr: models.ErrChatNotFound},
		{name: "missing detail"},
		{name: "missing chat", detail: &models.ChatDetail{}},
		{name: "profile missing", detail: &models.ChatDetail{Chat: &models.Chat{Type: "dialog"}, PeerID: &peer}, want: "Удалённый пользователь"},
		{name: "profile error", detail: &models.ChatDetail{Chat: &models.Chat{Type: "dialog"}, PeerID: &peer}, profileErr: lookupErr},
		{name: "nickname fallback", detail: &models.ChatDetail{Chat: &models.Chat{Type: "dialog"}, PeerID: &peer}, profile: &models.MemberProfile{Nickname: "peer_nick"}, want: "peer_nick"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo := &mockChatRepo{detail: tc.detail, detailErr: tc.repoErr}
			calls := 0
			client := listTestUsers{profiles: func(_ context.Context, ids []uuid.UUID) (map[uuid.UUID]*models.MemberProfile, error) {
				calls++
				if !slices.Equal(ids, []uuid.UUID{peer}) {
					t.Fatalf("profile ids = %v", ids)
				}
				return map[uuid.UUID]*models.MemberProfile{peer: tc.profile}, tc.profileErr
			}}
			got, err := NewChatUsecase(repo, client, nil, slog.Default()).GetChatDetail(t.Context(), user, chat)
			wantErr := tc.repoErr
			if wantErr == nil {
				wantErr = tc.profileErr
			}
			if !errors.Is(err, wantErr) {
				t.Fatalf("err=%v want=%v", err, wantErr)
			}
			wantCalls := 0
			if tc.detail != nil && tc.detail.Chat != nil {
				wantCalls = 1
			}
			if calls != wantCalls {
				t.Fatalf("profile calls = %d, want %d", calls, wantCalls)
			}
			if wantErr != nil {
				if got != nil || err == nil {
					t.Fatalf("detail=%v err=%v", got, err)
				}
				return
			}
			if got != tc.detail || (wantCalls == 1 && got.Chat.Name != tc.want) {
				t.Fatalf("detail=%v, expected %+v", got, tc.detail)
			}
		})
	}
}

func TestChatGroupMemberSortingAndProfileFailures(t *testing.T) {
	a := uuid.MustParse("00000000-0000-0000-0000-000000000001")
	b := uuid.MustParse("00000000-0000-0000-0000-000000000002")
	c, d := uuid.New(), uuid.New()
	profiles := map[uuid.UUID]*models.MemberProfile{
		a: {Nickname: "same"}, b: {Nickname: "same"}, c: {Nickname: "owner"},
	}
	lookupErr := errors.New("profiles unavailable")
	for _, fail := range []bool{false, true} {
		repo := &mockChatRepo{members: []models.ChatMember{{UserID: b, Role: "member"}, {UserID: c, Role: "creator"}, {UserID: a, Role: "member"}, {UserID: d, Role: "member"}}}
		client := listTestUsers{profiles: func(_ context.Context, ids []uuid.UUID) (map[uuid.UUID]*models.MemberProfile, error) {
			if !slices.Equal(ids, []uuid.UUID{b, c, a, d}) {
				t.Fatalf("member IDs = %v", ids)
			}
			if fail {
				return nil, lookupErr
			}
			return profiles, nil
		}}
		members, err := NewChatUsecase(repo, client, nil, slog.Default()).GetListMembers(t.Context(), uuid.New(), uuid.New())
		if fail {
			if members != nil || !errors.Is(err, lookupErr) {
				t.Fatalf("members=%v err=%v", members, err)
			}
			continue
		}
		if err != nil || len(members) != 4 {
			t.Fatalf("members=%v err=%v", members, err)
		}
		for i, id := range []uuid.UUID{c, d, a, b} {
			if members[i].UserID != id || members[i].Profile != profiles[id] {
				t.Fatalf("member %d = %+v want %v", i, members[i], id)
			}
		}
	}
}

func TestChatNotificationRecipientRouting(t *testing.T) {
	sender, plain, muted, chat := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	remoteErr := errors.New("database unavailable")
	for _, fail := range []bool{false, true} {
		repo := listTestRepo{recipients: func(_ context.Context, id uuid.UUID) ([]models.ChatNotificationRecipient, error) {
			if id != chat {
				t.Fatalf("chat=%v", id)
			}
			if fail {
				return nil, remoteErr
			}
			return []models.ChatNotificationRecipient{{UserID: sender}, {UserID: plain}, {UserID: muted, IsMuted: true}}, nil
		}}
		notify, activity, err := NewChatUsecase(repo, nil, nil, slog.Default()).GetNewMessageRecipients(t.Context(), chat, sender)
		if fail {
			if !errors.Is(err, remoteErr) || notify != nil || activity != nil {
				t.Fatalf("notify=%v activity=%v err=%v", notify, activity, err)
			}
			continue
		}
		if err != nil || !slices.Equal(notify, []uuid.UUID{plain}) || !slices.Equal(activity, []uuid.UUID{sender, muted}) {
			t.Fatalf("notify=%v activity=%v err=%v", notify, activity, err)
		}
	}
}
