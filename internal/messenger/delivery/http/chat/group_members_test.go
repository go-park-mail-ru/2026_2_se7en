package chat

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	httpjson "github.com/go-park-mail-ru/2026_2_se7en/internal/infrastructure/http/json"
	"github.com/go-park-mail-ru/2026_2_se7en/internal/infrastructure/http/middleware"
	"github.com/go-park-mail-ru/2026_2_se7en/internal/messenger/models"
	chatrepo "github.com/go-park-mail-ru/2026_2_se7en/internal/messenger/repository/chat"
	chatusecase "github.com/go-park-mail-ru/2026_2_se7en/internal/messenger/usecase/chat"
	"github.com/google/uuid"
	"github.com/pashagolub/pgxmock/v5"
)

type groupProfiles struct {
	chatusecase.UserClient
	load func([]uuid.UUID) (map[uuid.UUID]*models.MemberProfile, error)
}

func (p groupProfiles) GetProfiles(_ context.Context, ids []uuid.UUID) (map[uuid.UUID]*models.MemberProfile, error) {
	return p.load(ids)
}

type groupFixture struct {
	pool                 pgxmock.PgxPoolIface
	actor, group, target uuid.UUID
	events               *mockBroadcaster
	mux                  *http.ServeMux
	profiles             *groupProfiles
}

func newGroupFixture(t *testing.T) *groupFixture {
	t.Helper()
	pool, err := pgxmock.NewPool()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := pool.ExpectationsWereMet(); err != nil {
			t.Error(err)
		}
		pool.Close()
	})
	f := &groupFixture{pool: pool, actor: uuid.New(), group: uuid.New(), target: uuid.New(), events: &mockBroadcaster{}, mux: http.NewServeMux(), profiles: &groupProfiles{}}
	log := slog.Default()
	uc := chatusecase.NewChatUsecase(chatrepo.NewChatRepository(pool, log), f.profiles, nil, log)
	d := NewChatDeliveryHttpImpl(uc, f.events, log)
	f.mux.HandleFunc("GET /chats/{id}/members", d.HandleGetListMembers)
	f.mux.HandleFunc("DELETE /chats/{id}/leave", d.HandleLeaveGroup)
	f.mux.Handle("POST /chats/{id}/members", httpjson.NewJSONDecoder(d.HandleAddMember, log))
	f.mux.Handle("POST /chats/{id}/transfer-creator", httpjson.NewJSONDecoder(d.HandleChangeGroupCreator, log))
	return f
}

func (f *groupFixture) request(method, path, body string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, "/chats/"+f.group.String()+path, strings.NewReader(body))
	w := httptest.NewRecorder()
	f.mux.ServeHTTP(w, r.WithContext(middleware.NewAuthContext(r.Context(), f.actor)))
	return w
}

func (f *groupFixture) expectDetail(role string) {
	rows := pgxmock.NewRows(strings.Fields("id icon peer name description type count created updated deleted role public comments muted")).
		AddRow(f.group, nil, nil, "Team", nil, "group", 2, time.Time{}, time.Time{}, nil, role, false, false, false)
	f.pool.ExpectQuery("from chat c").WithArgs(f.actor, f.group).WillReturnRows(rows)
}

func (f *groupFixture) expectActorRole(role string) {
	f.pool.ExpectBegin()
	f.pool.ExpectQuery("select c.type, role.type").WithArgs(f.actor, f.group).
		WillReturnRows(pgxmock.NewRows([]string{"type", "role"}).AddRow(models.ChatTypeGroup, models.ChatRole(role)))
}

func (f *groupFixture) expectLeave() {
	f.pool.ExpectExec("set deleted_at = now").WithArgs(f.group, f.actor).WillReturnResult(pgxmock.NewResult("UPDATE", 1))
	f.pool.ExpectExec("members_count = members_count - 1").WithArgs(f.group).WillReturnResult(pgxmock.NewResult("UPDATE", 1))
}

func (f *groupFixture) expectAudience(ids ...uuid.UUID) {
	rows := pgxmock.NewRows([]string{"user_id"})
	for _, id := range ids {
		rows.AddRow(id)
	}
	f.pool.ExpectQuery("select member.user_id").WithArgs(f.group).WillReturnRows(rows)
}

func assertGroupError(t *testing.T, w *httptest.ResponseRecorder, status int, code string) {
	t.Helper()
	var got struct {
		Code string `json:"code"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil || w.Code != status || got.Code != code {
		t.Fatalf("want %d %q, got %d %s", status, code, w.Code, w.Body.String())
	}
}

func TestGroupMemberList(t *testing.T) {
	f := newGroupFixture(t)
	member := uuid.New()
	f.expectDetail("member")
	rows := pgxmock.NewRows([]string{"user_id", "role"}).AddRow(f.actor, "member").AddRow(member, "member").AddRow(f.target, "admin")
	f.pool.ExpectQuery("select member.user_id, role.type").WithArgs(f.group, f.actor).WillReturnRows(rows)
	f.profiles.load = func(ids []uuid.UUID) (map[uuid.UUID]*models.MemberProfile, error) {
		if !slices.Equal(ids, []uuid.UUID{f.actor, member, f.target}) {
			t.Fatalf("profile batch = %v", ids)
		}
		return map[uuid.UUID]*models.MemberProfile{
			f.actor: {UserID: f.actor, Nickname: "zoe"}, member: {UserID: member, Nickname: "ada"}, f.target: {UserID: f.target, Nickname: "pat"},
		}, nil
	}
	f.events.onlineUsers = map[uuid.UUID]bool{member: true}
	rec := f.request("GET", "/members", "")
	var page struct {
		Items []struct {
			ID      uuid.UUID `json:"user_id"`
			Role    string    `json:"role"`
			Online  bool      `json:"is_online"`
			Profile struct {
				Nickname string `json:"nickname"`
			} `json:"profile"`
		} `json:"items"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &page); err != nil || rec.Code != 200 || len(page.Items) != 3 {
		t.Fatalf("unexpected member list: %d %s", rec.Code, rec.Body.String())
	}
	for i, want := range []struct {
		id         uuid.UUID
		role, nick string
		online     bool
	}{{f.target, "admin", "pat", false}, {member, "member", "ada", true}, {f.actor, "member", "zoe", false}} {
		got := page.Items[i]
		if got.ID != want.id || got.Online != want.online || got.Role != want.role || got.Profile.Nickname != want.nick {
			t.Fatalf("member at %d: %+v", i, got)
		}
	}
}

func TestInviteGroupMember(t *testing.T) {
	for _, tc := range []struct {
		name, role    string
		present       bool
		count, status int
		code          string
	}{
		{"admin fills the last spot", "admin", false, 99, 201, ""},
		{"already in group", "creator", true, 0, 409, "CONFLICT"},
		{"at member limit", "admin", false, 100, 409, "CHAT_FULL"},
		{"ordinary member cannot invite", "member", false, 0, 403, "FORBIDDEN"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newGroupFixture(t)
			f.expectDetail(tc.role)
			if tc.role != "member" {
				f.profiles.load = func(ids []uuid.UUID) (map[uuid.UUID]*models.MemberProfile, error) {
					if !slices.Equal(ids, []uuid.UUID{f.target}) {
						t.Fatalf("profile batch = %v", ids)
					}
					return map[uuid.UUID]*models.MemberProfile{f.target: {UserID: f.target, Nickname: "ada"}}, nil
				}
				f.expectActorRole(tc.role)
				f.pool.ExpectQuery("select exists").WithArgs(f.target, f.group).WillReturnRows(pgxmock.NewRows([]string{"exists"}).AddRow(tc.present))
				if !tc.present {
					f.pool.ExpectQuery("select count").WithArgs(f.group).WillReturnRows(pgxmock.NewRows([]string{"count"}).AddRow(tc.count))
				}
				if tc.status == 201 {
					role := uuid.New()
					f.pool.ExpectQuery("select id from chat_role").WithArgs("member").WillReturnRows(pgxmock.NewRows([]string{"id"}).AddRow(role))
					f.pool.ExpectExec("insert into user_in_chat").WithArgs(f.target, f.group, role, models.ChatTypeGroup).WillReturnResult(pgxmock.NewResult("INSERT", 1))
					f.pool.ExpectExec("members_count = members_count \\+ 1").WithArgs(f.group).WillReturnResult(pgxmock.NewResult("UPDATE", 1))
					f.pool.ExpectCommit()
					f.expectAudience(f.actor, f.target)
				} else {
					f.pool.ExpectRollback()
				}
			}
			rec := f.request("POST", "/members", fmt.Sprintf(`{"user_id":%q}`, f.target))
			if tc.status != 201 {
				assertGroupError(t, rec, tc.status, tc.code)
				if len(f.events.events) != 0 {
					t.Fatal("failed invite was broadcast")
				}
				return
			}
			var added ChatMemberResponse
			if err := json.Unmarshal(rec.Body.Bytes(), &added); err != nil || rec.Code != 201 || added.UserID != f.target || added.Role != "member" || added.Profile == nil || added.Profile.Nickname != "ada" {
				t.Fatalf("unexpected addition: %d %s", rec.Code, rec.Body.String())
			}
			if !f.events.chatCalled || !f.events.userCalled || f.events.chatID != f.group || f.events.events[0].Type != models.EventMemberAdded {
				t.Fatalf("missing member-added broadcast: %+v", f.events)
			}
		})
	}
}

func TestGroupOwnershipAndExit(t *testing.T) {
	for _, tc := range []struct {
		name, role          string
		leave, targetExists bool
		status              int
		code                string
	}{
		{"owner stays as member", "creator", false, true, 204, ""},
		{"owner transfers and leaves", "creator", true, true, 204, ""},
		{"new owner is no longer a member", "creator", false, false, 404, "NOT_FOUND"},
		{"admin cannot transfer ownership", "admin", false, true, 403, "FORBIDDEN"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newGroupFixture(t)
			f.expectActorRole(tc.role)
			if tc.role == "creator" {
				var changed int64
				if tc.targetExists {
					changed = 1
				}
				f.pool.ExpectExec("set role_id = role.id").WithArgs(f.group, f.target, "creator").WillReturnResult(pgxmock.NewResult("UPDATE", changed))
			}
			if tc.status == 204 {
				if tc.leave {
					f.expectLeave()
				} else {
					f.pool.ExpectExec("set role_id = role.id").WithArgs(f.group, f.actor, "member").WillReturnResult(pgxmock.NewResult("UPDATE", 1))
				}
				f.pool.ExpectCommit()
				if tc.leave {
					f.expectAudience(f.target)
				} else {
					f.expectAudience(f.actor, f.target)
				}
			} else {
				f.pool.ExpectRollback()
			}
			rec := f.request("POST", "/transfer-creator", fmt.Sprintf(`{"user_id":%q,"leave":%t}`, f.target, tc.leave))
			if tc.status != 204 {
				assertGroupError(t, rec, tc.status, tc.code)
				if len(f.events.events) != 0 || f.events.revokeCalled {
					t.Fatal("failed transfer changed client state")
				}
				return
			}
			if rec.Code != 204 || rec.Body.Len() != 0 || f.events.revokeCalled != tc.leave {
				t.Fatalf("transfer: status %d, body %s, revoked %v", rec.Code, rec.Body.String(), f.events.revokeCalled)
			}
			var newOwner, oldMember bool
			for _, event := range f.events.events {
				if event.Type != models.EventMemberUpdated {
					continue
				}
				p := event.Payload.(map[string]any)
				if p["chat_id"] != f.group {
					t.Fatalf("unexpected group in event: %v", p)
				}
				newOwner = newOwner || (p["user_id"] == f.target && p["role"] == "creator")
				oldMember = oldMember || (p["user_id"] == f.actor && p["role"] == "member")
			}
			if !newOwner || oldMember == tc.leave {
				t.Fatalf("unexpected role broadcasts: %+v", f.events.events)
			}
		})
	}
	for _, role := range []string{"creator", "member"} {
		t.Run(role+" attempts to leave without transfer", func(t *testing.T) {
			f := newGroupFixture(t)
			f.expectActorRole(role)
			f.pool.ExpectQuery("select role.type").WithArgs(f.group, f.actor).WillReturnRows(pgxmock.NewRows([]string{"role"}).AddRow(role))
			if role == "creator" {
				f.pool.ExpectRollback()
			} else {
				f.expectLeave()
				f.pool.ExpectCommit()
				f.expectAudience(f.target)
			}
			rec := f.request("DELETE", "/leave", "")
			if role == "creator" {
				assertGroupError(t, rec, 403, "FORBIDDEN")
				if f.events.revokeCalled || len(f.events.events) != 0 {
					t.Fatal("owner removed without a successor")
				}
				return
			}
			if rec.Code != 204 || rec.Body.Len() != 0 || !f.events.revokeCalled || f.events.chatID != f.group || f.events.userID != f.actor {
				t.Fatalf("exit: status %d, events %+v", rec.Code, f.events)
			}
		})
	}
}
