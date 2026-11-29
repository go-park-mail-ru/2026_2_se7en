package chat

import (
	"context"

	"github.com/go-park-mail-ru/2026_2_se7en/internal/infrastructure/http/observability/logger"
	"github.com/go-park-mail-ru/2026_2_se7en/internal/messenger/models"
	"github.com/google/uuid"
)

func (uc *ChatUsecaseImpl) CreateDialog(ctx context.Context, userID, peerID uuid.UUID) (*models.ChatDetail, models.DialogStatus, error) {
	if userID == peerID {
		return nil, models.DialogExisting,
			models.ErrInvalidChatOperation
	}

	profiles, err := uc.userClient.GetProfiles(
		ctx,
		[]uuid.UUID{peerID},
	)
	if err != nil {
		return nil, models.DialogExisting, err
	}

	profile := profiles[peerID]
	if profile == nil {
		return nil, models.DialogExisting,
			models.ErrUserNotFound
	}

	chatID, dialogStatus, err := uc.repo.CreateChat(ctx, userID, peerID)
	if err != nil {
		uc.log.ErrorContext(ctx, "CreateDialog failed", logger.Error(err))
		return nil, models.DialogExisting, err
	}

	detail, err := uc.repo.GetChat(ctx, userID, chatID)
	if err != nil {
		uc.log.ErrorContext(ctx, "CreateDialog failed", logger.Error(err))
		return nil, models.DialogExisting, err
	}

	applyDialogProfile(detail.Chat, &detail.IconURL, profile)

	return detail, dialogStatus, nil
}

func (uc *ChatUsecaseImpl) HideDialog(ctx context.Context, userID, chatID uuid.UUID) error {
	return uc.repo.HideDialog(ctx, userID, chatID)
}
