package chat

import (
	"context"
	"github.com/go-park-mail-ru/2026_2_se7en/internal/apperrors"
	"github.com/go-park-mail-ru/2026_2_se7en/internal/messenger/models"
	"github.com/google/uuid"
	"slices"
)

func (r *ChatRepositoryImpl) GetInitialMessageWindow(ctx context.Context, userID, chatID uuid.UUID, limit int) (models.InitialMessageWindow, error) {
	var window models.InitialMessageWindow
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return window, apperrors.WrapDatabase(err)
	}
	defer tx.Rollback(ctx)
	if _, err = tx.Exec(ctx, "SET TRANSACTION ISOLATION LEVEL REPEATABLE READ, READ ONLY"); err != nil {
		return window, apperrors.WrapDatabase(err)
	}
	snapshot := &ChatRepositoryImpl{log: r.log, pool: tx}
	const visibleChat = sqlChatDetail + ` and (member.id is not null or (c.type='channel' and c.is_public))`
	detail, err := scanDetail(tx.QueryRow(ctx, visibleChat, userID, chatID))
	if err != nil {
		return window, err
	}
	var unread []models.Message
	if detail.Role != "guest" {
		unread, err = snapshot.GetForwardMessages(ctx, userID, chatID, limit+1, nil)
		if err != nil {
			return window, err
		}
	}
	olderLimit := limit
	if len(unread) > 0 {
		first := unread[0].ID
		window.FirstUnreadID = &first
		// Reserve up to a third of the window for context, filling spare slots on either side.
		olderLimit = max(limit/3, limit-len(unread))
	}
	older, err := snapshot.GetListMessages(ctx, userID, chatID, olderLimit+1, window.FirstUnreadID)
	if err != nil {
		return models.InitialMessageWindow{}, err
	}
	if len(older) > olderLimit {
		window.HasMoreOlder = true
		older = older[:olderLimit]
	}
	recentLimit := limit - len(older)
	if len(unread) > recentLimit {
		window.HasMoreNewer = true
		unread = unread[:recentLimit]
	}
	slices.Reverse(unread)
	window.Items = append(unread, older...)
	if err = tx.Commit(ctx); err != nil {
		return models.InitialMessageWindow{}, apperrors.WrapDatabase(err)
	}
	return window, nil
}
