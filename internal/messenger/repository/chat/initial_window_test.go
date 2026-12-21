package chat

import (
	"fmt"
	"testing"

	"github.com/go-park-mail-ru/2026_2_se7en/internal/messenger/models"
	"github.com/google/uuid"
)

func TestPostgresInitialWindowAndListReceipts(t *testing.T) {
	r := postgresChatRepository(t)
	ctx := t.Context()
	owner, reader := uuid.New(), uuid.New()
	id, _, err := r.CreateChat(ctx, owner, reader)
	if err != nil {
		t.Fatal(err)
	}
	empty, err := r.GetInitialMessageWindow(ctx, reader, id, 50)
	if err != nil || len(empty.Items) != 0 || empty.FirstUnreadID != nil || empty.HasMoreOlder || empty.HasMoreNewer {
		t.Fatalf("empty: %+v %v", empty, err)
	}
	var ids []uuid.UUID
	for i := 1; i <= 75; i++ {
		body := fmt.Sprintf("Window %d", i)
		m, err := r.CreateMessage(ctx, owner, id, nil, nil, &body, "text")
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, m.ID)
	}
	check := func(user uuid.UUID, limit, first, last, anchor int, older, newer bool) {
		t.Helper()
		got, err := r.GetInitialMessageWindow(ctx, user, id, limit)
		if err != nil || len(got.Items) != last-first+1 || got.HasMoreOlder != older || got.HasMoreNewer != newer {
			t.Fatalf("wanted [%d,%d], older=%t newer=%t: got len=%d older=%t newer=%t err=%v", first, last, older, newer, len(got.Items), got.HasMoreOlder, got.HasMoreNewer, err)
		}
		if anchor == 0 && got.FirstUnreadID != nil || anchor > 0 && (got.FirstUnreadID == nil || *got.FirstUnreadID != ids[anchor-1]) {
			t.Fatalf("unexpected first unread %v; want position %d", got.FirstUnreadID, anchor)
		}
		for j, m := range got.Items {
			if m.ID != ids[last-j-1] {
				t.Fatalf("row %d not in descending sequence", j)
			}
		}
	}
	// No messages from someone else; all-unread; short bounded request.
	check(owner, 50, 26, 75, 0, true, false)
	check(reader, 50, 1, 50, 1, false, true)
	check(reader, 1, 1, 1, 1, false, true)
	receipt := func(last int, read bool) {
		t.Helper()
		rows, err := r.GetListUserChats(ctx, owner, 10, "", nil, uuid.Nil, "", nil)
		if err != nil || len(rows) != 1 || rows[0].LastMessage == nil {
			t.Fatalf("missing preview: %v", err)
		}
		p := rows[0].LastMessage
		if p.ID != ids[last-1] || p.UserID != owner || p.IsRead != read {
			t.Fatalf("wrong receipt: %+v", p)
		}
	}
	receipt(75, false)
	if _, err = r.MarkMessageRead(ctx, reader, id, ids[19]); err != nil {
		t.Fatal(err)
	}
	check(reader, 50, 5, 54, 21, true, true)
	if _, err = r.MarkMessageRead(ctx, reader, id, ids[72]); err != nil {
		t.Fatal(err)
	}
	check(reader, 50, 26, 75, 74, true, false)
	if _, _, err = r.DeleteMessage(ctx, reader, id, ids[73], models.MessageDeleteScopeMe); err != nil {
		t.Fatal(err)
	}
	check(reader, 50, 26, 75, 75, true, false)
	got, err := r.GetInitialMessageWindow(ctx, reader, id, 50)
	if err != nil || !got.Items[1].IsDeleted || got.Items[1].Content != nil {
		t.Fatal("hidden content visible")
	}
	if _, err = r.MarkMessageRead(ctx, reader, id, ids[74]); err != nil {
		t.Fatal(err)
	}
	check(reader, 50, 26, 75, 0, true, false)
	receipt(75, true)
	if _, _, err = r.DeleteMessage(ctx, owner, id, ids[74], models.MessageDeleteScopeEveryone); err != nil {
		t.Fatal(err)
	}
	receipt(74, true)
	_, err = r.GetInitialMessageWindow(ctx, uuid.New(), id, 50)
	requireChatError(t, err, models.ErrChatNotFound)
}

func TestPostgresInitialWindowMembershipAndPublicPosts(t *testing.T) {
	r := postgresChatRepository(t)
	ctx := t.Context()
	owner, member, guest := uuid.New(), uuid.New(), uuid.New()
	grp, err := r.CreateGroup(ctx, owner, "Window group", nil, []uuid.UUID{member})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = r.GetInitialMessageWindow(ctx, member, grp.Chat.ID, 20); err != nil {
		t.Fatal(err)
	}
	if err = r.RemoveMember(ctx, owner, grp.Chat.ID, member); err != nil {
		t.Fatal(err)
	}
	_, err = r.GetInitialMessageWindow(ctx, member, grp.Chat.ID, 20)
	requireChatError(t, err, models.ErrChatNotFound)
	_, err = r.GetInitialMessageWindow(ctx, guest, uuid.New(), 20)
	requireChatError(t, err, models.ErrChatNotFound)
	for _, public := range []bool{false, true} {
		c, err := r.CreateChannel(ctx, owner, "Window channel", nil, public, true)
		if err != nil {
			t.Fatal(err)
		}
		text := "Window post"
		post, err := r.CreateMessage(ctx, owner, c.Chat.ID, nil, nil, &text, "text")
		if err != nil {
			t.Fatal(err)
		}
		if _, err = r.CreateMessage(ctx, owner, c.Chat.ID, &post.ID, nil, &text, "text"); err != nil {
			t.Fatal(err)
		}
		got, err := r.GetInitialMessageWindow(ctx, guest, c.Chat.ID, 20)
		if !public {
			requireChatError(t, err, models.ErrChatNotFound)
			continue
		}
		if err != nil || len(got.Items) != 1 || got.Items[0].ID != post.ID || got.FirstUnreadID != nil {
			t.Fatalf("public post window: %+v %v", got, err)
		}
	}
}
