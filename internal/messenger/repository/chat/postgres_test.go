package chat

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/go-park-mail-ru/2026_2_se7en/internal/messenger/models"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

func postgresChatRepository(t *testing.T) *ChatRepositoryImpl {
	t.Helper()
	dsn := os.Getenv("SE7EN_TEST_POSTGRES")
	if dsn == "" {
		t.Skip("set SE7EN_TEST_POSTGRES to run against PostgreSQL")
	}

	config, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		t.Fatal(err)
	}
	ctx := t.Context()
	admin, err := pgxpool.NewWithConfig(ctx, config)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(admin.Close)
	schema := pgx.Identifier{"chat_test_" + strings.ReplaceAll(uuid.NewString(), "-", "_")}.Sanitize()
	if _, err := admin.Exec(ctx, "create schema "+schema); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		cleanup, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if _, err := admin.Exec(cleanup, "drop schema "+schema+" cascade"); err != nil {
			t.Errorf("drop test schema: %v", err)
		}
	})

	config.ConnConfig.RuntimeParams["search_path"] = schema
	pool, err := pgxpool.NewWithConfig(ctx, config)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	for _, filename := range []string{"001_init.sql", "008_message_views.sql", "009_channel_comments.sql", "009_seed_stickers.sql"} {
		migration, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "migrations", "messenger", filename))
		if err != nil {
			t.Fatal(err)
		}
		up, _, _ := strings.Cut(string(migration), "---- create above / drop below ----")
		if _, err := pool.Exec(ctx, up); err != nil {
			t.Fatalf("apply %s: %v", filename, err)
		}
	}
	return NewChatRepository(pool, slog.Default())
}

func requireChatError(t *testing.T, got, want error) {
	t.Helper()
	if !errors.Is(got, want) {
		t.Fatalf("error = %v, want %v", got, want)
	}
}

func TestPostgresGroupMembershipAndPermissions(t *testing.T) {
	repo := postgresChatRepository(t)
	ctx := t.Context()
	owner, admin, member, outsider := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	detail, err := repo.CreateGroup(ctx, owner, "Planning", nil, []uuid.UUID{admin})
	if err != nil || detail.Role != "creator" || detail.Chat.MembersCount != 2 || detail.Chat.Type != "group" {
		t.Fatalf("created group = %+v, error %v", detail, err)
	}
	id := detail.Chat.ID

	_, err = repo.AddMember(ctx, admin, id, member)
	requireChatError(t, err, models.ErrChatPermissionDenied)
	promoted, err := repo.UpdateMemberRole(ctx, owner, id, admin, "admin")
	if err != nil || promoted.Role != "admin" || promoted.UserID != admin {
		t.Fatalf("promoted member = %+v, error %v", promoted, err)
	}
	_, err = repo.UpdateMemberRole(ctx, admin, id, owner, "member")
	requireChatError(t, err, models.ErrChatPermissionDenied)
	_, err = repo.UpdateMemberRole(ctx, owner, id, outsider, "admin")
	requireChatError(t, err, models.ErrChatMemberNotFound)
	_, err = repo.UpdateMemberRole(ctx, owner, id, admin, "creator")
	requireChatError(t, err, models.ErrInvalidChatOperation)

	added, err := repo.AddMember(ctx, admin, id, member)
	if err != nil || added.UserID != member || added.Role != "member" {
		t.Fatalf("added member = %+v, error %v", added, err)
	}
	_, err = repo.AddMember(ctx, admin, id, member)
	requireChatError(t, err, models.ErrChatMemberExists)
	membership, err := repo.IsMember(ctx, member, id)
	if err != nil || !membership.IsMember {
		t.Fatalf("membership = %+v, error %v", membership, err)
	}

	name, description := "Release planning", "Preparation and follow-up"
	detail, err = repo.UpdateGroup(ctx, admin, id, &name, &description, true, nil, nil)
	if err != nil || detail.Chat.Name != name || detail.Chat.Description == nil || *detail.Chat.Description != description {
		t.Fatalf("updated group = %+v, error %v", detail, err)
	}
	visibility := true
	_, err = repo.UpdateGroup(ctx, owner, id, nil, nil, false, &visibility, nil)
	requireChatError(t, err, models.ErrInvalidChatOperation)
	_, err = repo.UpdateGroup(ctx, member, id, &name, nil, false, nil, nil)
	requireChatError(t, err, models.ErrChatPermissionDenied)

	firstIcon, secondIcon := uuid.New(), uuid.New()
	detail, previous, err := repo.UpdateGroupAvatar(ctx, admin, id, firstIcon)
	if err != nil || previous != nil || detail.Chat.IconID == nil || *detail.Chat.IconID != firstIcon {
		t.Fatalf("first group avatar = %+v, previous %v, error %v", detail, previous, err)
	}
	_, previous, err = repo.UpdateGroupAvatar(ctx, owner, id, secondIcon)
	if err != nil || previous == nil || *previous != firstIcon {
		t.Fatalf("previous avatar = %v, error %v", previous, err)
	}
	_, _, err = repo.UpdateGroupAvatar(ctx, member, id, firstIcon)
	requireChatError(t, err, models.ErrChatPermissionDenied)

	members, err := repo.GetListMembers(ctx, owner, id)
	if err != nil || len(members) != 3 {
		t.Fatalf("member list = %+v, error %v", members, err)
	}
	active, err := repo.GetActiveMemberIDs(ctx, id)
	if err != nil || len(active) != 3 {
		t.Fatalf("active members = %v, error %v", active, err)
	}
	requireChatError(t, repo.RemoveMember(ctx, admin, id, owner), models.ErrChatPermissionDenied)
	requireChatError(t, repo.RemoveMember(ctx, member, id, admin), models.ErrChatPermissionDenied)
	requireChatError(t, repo.RemoveMember(ctx, admin, id, outsider), models.ErrChatMemberNotFound)
	requireChatError(t, repo.RemoveMember(ctx, admin, id, member), nil)

	detail, err = repo.GetChat(ctx, owner, id)
	if err != nil || detail.Chat.MembersCount != 2 {
		t.Fatalf("group after removal = %+v, error %v", detail, err)
	}
	requireChatError(t, repo.DeleteChat(ctx, admin, id), models.ErrChatPermissionDenied)
	requireChatError(t, repo.DeleteChat(ctx, owner, id), nil)
	_, err = repo.GetChat(ctx, owner, id)
	requireChatError(t, err, models.ErrChatNotFound)
}

func TestPostgresDialogMessageLifecycle(t *testing.T) {
	repo := postgresChatRepository(t)
	ctx := t.Context()
	alice, bob, outsider := uuid.New(), uuid.New(), uuid.New()
	_, _, err := repo.CreateChat(ctx, alice, alice)
	requireChatError(t, err, models.ErrInvalidChatOperation)
	id, state, err := repo.CreateChat(ctx, alice, bob)
	if err != nil || state != models.DialogCreated || id == uuid.Nil {
		t.Fatalf("new dialog = %v, state %v, error %v", id, state, err)
	}
	got, state, err := repo.CreateChat(ctx, bob, alice)
	if err != nil || got != id || state != models.DialogExisting {
		t.Fatalf("existing dialog = %v, state %v, error %v", got, state, err)
	}
	peers, err := repo.GetDialogPeerIDs(ctx, bob)
	if err != nil || len(peers) != 1 || peers[0] != alice {
		t.Fatalf("peers = %v, error %v", peers, err)
	}

	body, replyBody := "Integration deadline", "I will check"
	_, err = repo.CreateMessage(ctx, outsider, id, nil, nil, &body, "text")
	requireChatError(t, err, models.ErrChatNotFound)
	first, err := repo.CreateMessage(ctx, alice, id, nil, nil, &body, "text")
	if err != nil || first.ID == uuid.Nil || first.Content == nil || *first.Content != body {
		t.Fatalf("created message = %+v, error %v", first, err)
	}
	missing := uuid.New()
	_, err = repo.CreateMessage(ctx, bob, id, &missing, nil, &replyBody, "text")
	requireChatError(t, err, models.ErrMessageNotFound)
	reply, err := repo.CreateMessage(ctx, bob, id, &first.ID, nil, &replyBody, "text")
	if err != nil || reply.ReplyTo == nil || reply.ReplyTo.ID != first.ID {
		t.Fatalf("reply = %+v, error %v", reply, err)
	}
	msgs, err := repo.GetForwardMessages(ctx, bob, id, 10, &first.ID)
	if err != nil || len(msgs) != 1 || msgs[0].ID != reply.ID || msgs[0].ReplyTo == nil {
		t.Fatalf("messages after first = %+v, error %v", msgs, err)
	}
	exists, err := repo.MessageExists(ctx, id, first.ID)
	if err != nil || !exists {
		t.Fatalf("first message exists = %v, error %v", exists, err)
	}
	author, err := repo.GetMessageAuthor(ctx, id, first.ID)
	if err != nil || author != alice {
		t.Fatalf("first author = %v, error %v", author, err)
	}
	changed, err := repo.MarkMessageRead(ctx, bob, id, first.ID)
	if err != nil || !changed {
		t.Fatalf("marked read = %v, error %v", changed, err)
	}
	changed, err = repo.MarkMessageRead(ctx, bob, id, first.ID)
	if err != nil || changed {
		t.Fatalf("repeated mark read = %v, error %v", changed, err)
	}
	updated, changed, err := repo.UpdateMessage(ctx, alice, id, first.ID, "New deadline")
	if err != nil || !changed || !updated.IsEdited || updated.Content == nil || *updated.Content != "New deadline" {
		t.Fatalf("edited message = %+v, changed %v, error %v", updated, changed, err)
	}
	msgs, err = repo.SearchMessages(ctx, bob, nil, nil, 10, "DEADLINE")
	if err != nil || len(msgs) != 1 || msgs[0].ID != first.ID || msgs[0].ChatPeerID == nil || *msgs[0].ChatPeerID != alice {
		t.Fatalf("global search = %+v, error %v", msgs, err)
	}
	items, err := repo.GetListUserChats(ctx, bob, 10, "dialog", nil, uuid.Nil, "", nil)
	if err != nil || len(items) != 1 || items[0].LastMessage == nil || items[0].LastMessage.ID != reply.ID {
		t.Fatalf("chat list = %+v, error %v", items, err)
	}

	_, changed, err = repo.DeleteMessage(ctx, bob, id, first.ID, models.MessageDeleteScopeMe)
	if err != nil || !changed {
		t.Fatalf("hide for Bob = %v, error %v", changed, err)
	}
	for user, want := range map[uuid.UUID]int{alice: 1, bob: 0} {
		matches, err := repo.SearchMessages(ctx, user, &id, nil, 10, "deadline")
		if err != nil || len(matches) != want {
			t.Fatalf("search for %v found %d, want %d, error %v", user, len(matches), want, err)
		}
	}
	_, changed, err = repo.DeleteMessage(ctx, alice, id, first.ID, models.MessageDeleteScopeEveryone)
	if err != nil || !changed {
		t.Fatalf("delete for everyone = %v, error %v", changed, err)
	}
	_, changed, err = repo.DeleteMessage(ctx, bob, id, reply.ID, models.MessageDeleteScopeMe)
	if err != nil || !changed {
		t.Fatalf("hide last message for Bob = %v, error %v", changed, err)
	}
	for user, want := range map[uuid.UUID]uuid.UUID{alice: reply.ID, bob: uuid.Nil} {
		items, err := repo.GetListUserChats(ctx, user, 10, "dialog", nil, uuid.Nil, "", nil)
		if err != nil || len(items) != 1 {
			t.Fatalf("chat list for %v = %+v, error %v", user, items, err)
		}
		var got uuid.UUID
		if preview := items[0].LastMessage; preview != nil {
			got = preview.ID
		}
		if got != want {
			t.Fatalf("last message for %v = %v, want %v", user, got, want)
		}
	}

	items, err = repo.GetListUserChats(ctx, alice, 10, "dialog", nil, uuid.Nil, "", nil)
	if err != nil || len(items) != 1 || items[0].UnreadCount != 1 {
		t.Fatalf("chat with unread reply = %+v, error %v", items, err)
	}
	_, changed, err = repo.DeleteMessage(ctx, alice, id, reply.ID, models.MessageDeleteScopeMe)
	if err != nil || !changed {
		t.Fatalf("hide unread reply for Alice = %v, error %v", changed, err)
	}
	items, err = repo.GetListUserChats(ctx, alice, 10, "dialog", nil, uuid.Nil, "", nil)
	if err != nil || len(items) != 1 || items[0].LastMessage != nil || items[0].UnreadCount != 0 {
		t.Fatalf("chat after hiding unread reply = %+v, error %v", items, err)
	}

	requireChatError(t, repo.HideDialog(ctx, bob, id), nil)
	_, err = repo.GetChat(ctx, bob, id)
	requireChatError(t, err, models.ErrChatNotFound)
	got, state, err = repo.CreateChat(ctx, bob, alice)
	if err != nil || got != id || state != models.DialogRestored {
		t.Fatalf("restored dialog = %v, state %v, error %v", got, state, err)
	}
}

func TestPostgresPublicChannelAndReadPosition(t *testing.T) {
	repo := postgresChatRepository(t)
	ctx := t.Context()
	owner, subscriber, stranger := uuid.New(), uuid.New(), uuid.New()
	channel, err := repo.CreateChannel(ctx, owner, "Announcements", nil, true, true)
	if err != nil || !channel.IsPublic || channel.Chat.Type != "channel" {
		t.Fatalf("created channel = %+v, error %v", channel, err)
	}
	id := channel.Chat.ID
	preview, err := repo.PreviewChannel(ctx, stranger, id)
	if err != nil || preview.Chat.ID != id || !preview.IsPublic {
		t.Fatalf("channel preview = %+v, error %v", preview, err)
	}
	detail, err := repo.SubscribeChannel(ctx, subscriber, id)
	if err != nil || detail.Role != "member" || detail.Chat.MembersCount != 2 {
		t.Fatalf("subscribe = %+v, error %v", detail, err)
	}
	detail, err = repo.SubscribeChannel(ctx, subscriber, id)
	if err != nil || detail.Chat.MembersCount != 2 {
		t.Fatalf("repeated subscribe = %+v, error %v", detail, err)
	}
	body := "Public announcement"
	_, err = repo.CreateMessage(ctx, subscriber, id, nil, nil, &body, "text")
	requireChatError(t, err, models.ErrChatPermissionDenied)
	post, err := repo.CreateMessage(ctx, owner, id, nil, nil, &body, "text")
	if err != nil {
		t.Fatal(err)
	}
	comment, err := repo.CreateMessage(ctx, subscriber, id, &post.ID, nil, &body, "text")
	if err != nil || comment.ReplyTo == nil || comment.ReplyTo.ID != post.ID {
		t.Fatalf("channel comment = %+v, error %v", comment, err)
	}
	_, err = repo.CreateMessage(ctx, subscriber, id, &comment.ID, nil, &body, "text")
	requireChatError(t, err, models.ErrMessageNotFound)
	posts, err := repo.GetListMessages(ctx, subscriber, id, 10, nil)
	if err != nil || len(posts) != 1 || posts[0].ID != post.ID || posts[0].CommentsCount != 1 {
		t.Fatalf("channel post list = %+v, error %v", posts, err)
	}
	comments, err := repo.GetMessageComments(ctx, subscriber, id, post.ID, 10, nil)
	if err != nil || len(comments) != 1 || comments[0].ID != comment.ID {
		t.Fatalf("channel comments = %+v, error %v", comments, err)
	}
	commentsEnabled := false
	detail, err = repo.UpdateGroup(ctx, owner, id, nil, nil, false, nil, &commentsEnabled)
	if err != nil || detail.CommentsEnabled {
		t.Fatalf("disable channel comments = %+v, error %v", detail, err)
	}
	_, err = repo.CreateMessage(ctx, subscriber, id, &post.ID, nil, &body, "text")
	requireChatError(t, err, models.ErrChatPermissionDenied)

	changed, err := repo.AdvanceChannelRead(ctx, subscriber, id, post.ID)
	if err != nil || !changed {
		t.Fatalf("advance = %v, error %v", changed, err)
	}
	changed, err = repo.AdvanceChannelRead(ctx, subscriber, id, post.ID)
	if err != nil || changed {
		t.Fatalf("repeated advance = %v, error %v", changed, err)
	}
	_, err = repo.AdvanceChannelRead(ctx, subscriber, id, uuid.New())
	requireChatError(t, err, models.ErrMessageNotFound)

	views, err := repo.RecordMessageViews(ctx, subscriber, id, []uuid.UUID{post.ID, post.ID, comment.ID})
	if err != nil || len(views) != 1 || views[0].MessageID != post.ID || !views[0].Changed || views[0].ViewsCount != 1 {
		t.Fatalf("first view = %+v, error %v", views, err)
	}
	views, err = repo.RecordMessageViews(ctx, subscriber, id, []uuid.UUID{post.ID})
	if err != nil || len(views) != 1 || views[0].Changed || views[0].ViewsCount != 1 {
		t.Fatalf("repeated view = %+v, error %v", views, err)
	}
	messages, err := repo.GetListMessages(ctx, stranger, id, 10, nil)
	if err != nil || len(messages) != 1 || messages[0].ViewsCount != 1 || messages[0].CommentsCount != 1 {
		t.Fatalf("public channel messages = %+v, error %v", messages, err)
	}

	private := false
	detail, err = repo.UpdateGroup(ctx, owner, id, nil, nil, false, &private, nil)
	if err != nil || detail.IsPublic {
		t.Fatalf("private channel = %+v, error %v", detail, err)
	}
	_, err = repo.PreviewChannel(ctx, stranger, id)
	requireChatError(t, err, models.ErrChatNotFound)
	_, err = repo.SubscribeChannel(ctx, stranger, id)
	requireChatError(t, err, models.ErrChatNotFound)
}

func TestPostgresConcurrentChannelViews(t *testing.T) {
	repo := postgresChatRepository(t)
	ctx := t.Context()
	owner := uuid.New()
	channel, err := repo.CreateChannel(ctx, owner, "News", nil, true, true)
	if err != nil {
		t.Fatal(err)
	}
	body := "Post"
	post, err := repo.CreateMessage(ctx, owner, channel.Chat.ID, nil, nil, &body, "text")
	if err != nil {
		t.Fatal(err)
	}

	const viewers = 8
	type result struct {
		views []models.MessageViewsCount
		err   error
	}
	start := make(chan struct{})
	results := make(chan result, viewers*2)
	for range viewers {
		user := uuid.New()
		for range 2 {
			go func() {
				<-start
				views, err := repo.RecordMessageViews(ctx, user, channel.Chat.ID, []uuid.UUID{post.ID})
				results <- result{views, err}
			}()
		}
	}
	close(start)
	counts := make(map[int]bool)
	for range viewers * 2 {
		res := <-results
		if res.err != nil || len(res.views) != 1 {
			t.Errorf("concurrent view = %+v, error %v", res.views, res.err)
			continue
		}
		v := res.views[0]
		if v.MessageID != post.ID || v.ViewsCount < 1 || v.ViewsCount > viewers {
			t.Errorf("unexpected view: %+v", v)
		}
		if v.Changed {
			if counts[v.ViewsCount] {
				t.Errorf("duplicate update for count %d", v.ViewsCount)
			}
			counts[v.ViewsCount] = true
		}
	}
	if len(counts) != viewers {
		t.Errorf("got %d distinct updates, want %d", len(counts), viewers)
	}
	views, err := repo.RecordMessageViews(ctx, owner, channel.Chat.ID, []uuid.UUID{post.ID})
	if err != nil || len(views) != 1 || views[0].Changed || views[0].ViewsCount != viewers {
		t.Fatalf("author view = %+v, error %v", views, err)
	}
}

func TestPostgresNotificationPreviewVisibility(t *testing.T) {
	repo, ctx := postgresChatRepository(t), t.Context()
	sender, recipient, guest := uuid.New(), uuid.New(), uuid.New()
	channel, err := repo.CreateChannel(ctx, sender, "Объявления", nil, true, true)
	requireChatError(t, err, nil)
	id := channel.Chat.ID
	_, err = repo.SubscribeChannel(ctx, recipient, id)
	requireChatError(t, err, nil)
	text := "Новое объявление"
	post, err := repo.CreateMessage(ctx, sender, id, nil, nil, &text, "text")
	requireChatError(t, err, nil)
	fetch := func(user, chat, message uuid.UUID, want error) *models.NotificationMessage {
		t.Helper()
		value, err := repo.GetNotificationMessage(ctx, user, chat, message)
		requireChatError(t, err, want)
		return value
	}
	preview := fetch(recipient, id, post.ID, nil)
	if preview.ChannelName == nil || *preview.ChannelName != "Объявления" || preview.Content == nil || *preview.Content != text {
		t.Fatalf("post = %+v", preview)
	}
	fetch(guest, id, post.ID, models.ErrMessageNotFound)
	fetch(sender, id, post.ID, models.ErrMessageNotFound)
	fetch(recipient, uuid.New(), post.ID, models.ErrMessageNotFound)
	requireChatError(t, repo.SetChatMuted(ctx, recipient, id, true), nil)
	fetch(recipient, id, post.ID, models.ErrMessageNotFound)
	requireChatError(t, repo.SetChatMuted(ctx, recipient, id, false), nil)
	comment, err := repo.CreateMessage(ctx, recipient, id, &post.ID, nil, &text, "text")
	requireChatError(t, err, nil)
	fetch(sender, id, comment.ID, models.ErrMessageNotFound)
	_, _, err = repo.DeleteMessage(ctx, recipient, id, post.ID, models.MessageDeleteScopeMe)
	requireChatError(t, err, nil)
	fetch(recipient, id, post.ID, models.ErrMessageNotFound)
}
