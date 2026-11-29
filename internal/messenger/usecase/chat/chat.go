package chat

import (
	"context"
	"log/slog"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/go-park-mail-ru/2026_2_se7en/internal/infrastructure/http/observability/logger"
	mediaavatar "github.com/go-park-mail-ru/2026_2_se7en/internal/media/usecase/avatar"
	"github.com/go-park-mail-ru/2026_2_se7en/internal/messenger/models"
	"github.com/google/uuid"
)

type ChatUsecaseImpl struct {
	log *slog.Logger

	repo          ChatRepository
	avatarUsecase mediaavatar.AvatarUsecase
}

func NewChatUsecase(repo ChatRepository, avatarUsecase mediaavatar.AvatarUsecase, baseLog *slog.Logger) *ChatUsecaseImpl {
	return &ChatUsecaseImpl{
		log:           logger.Scope(baseLog, logger.LayerUsecase, logger.ModuleChat),
		repo:          repo,
		avatarUsecase: avatarUsecase,
	}
}

func (uc *ChatUsecaseImpl) IsMember(ctx context.Context, userID, chatID uuid.UUID) (*models.ChatMembership, error) {
	return uc.repo.IsMember(ctx, userID, chatID)
}

func (uc *ChatUsecaseImpl) GetActiveMemberIDs(ctx context.Context, chatID uuid.UUID) ([]uuid.UUID, error) {
	return uc.repo.GetActiveMemberIDs(ctx, chatID)
}

func (uc *ChatUsecaseImpl) GetListUserChats(ctx context.Context, userID uuid.UUID, limit int, chatType string, cursorTime *time.Time, cursorID uuid.UUID) ([]*models.ChatListItem, error) {
	items, err := uc.repo.GetListUserChats(ctx, userID, limit, chatType, cursorTime, cursorID)
	if err != nil {
		uc.log.ErrorContext(ctx, "GetListUserChats failed", logger.Error(err))

		return nil, err
	}
	if items == nil {
		return []*models.ChatListItem{}, nil
	}
	return items, nil
}

func (uc *ChatUsecaseImpl) GetChatDetail(ctx context.Context, userID, chatID uuid.UUID) (*models.ChatDetail, error) {
	return uc.repo.GetChat(ctx, userID, chatID)
}

func (uc *ChatUsecaseImpl) UpdateMessage(
	ctx context.Context,
	userID, chatID, messageID uuid.UUID,
	content string,
) (*models.Message, bool, error) {
	if strings.TrimSpace(content) == "" || utf8.RuneCountInString(content) > 4096 {
		return nil, false, models.ErrMessageContentInvalid
	}
	return uc.repo.UpdateMessage(ctx, userID, chatID, messageID, content)
}

func (uc *ChatUsecaseImpl) DeleteMessage(
	ctx context.Context,
	userID, chatID, messageID uuid.UUID,
	scope string,
) (*models.Message, bool, error) {
	if scope != models.MessageDeleteScopeMe && scope != models.MessageDeleteScopeEveryone {
		return nil, false, models.ErrInvalidChatOperation
	}
	return uc.repo.DeleteMessage(ctx, userID, chatID, messageID, scope)
}

func (uc *ChatUsecaseImpl) DeleteChat(ctx context.Context, userID, chatID uuid.UUID) error {

	return uc.repo.DeleteChat(ctx, userID, chatID)
}
