package users

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/go-park-mail-ru/2026_2_se7en/internal/auth/models"
	"github.com/go-park-mail-ru/2026_2_se7en/internal/infrastructure/http/observability/logger"
	"github.com/google/uuid"
)

type UsersUsecaseImpl struct {
	log *slog.Logger

	usersRepo    UsersRepository
	fileClient   FileClient
	onlineClient OnlineStatusClient
}

func NewUsersUsecase(usersRepo UsersRepository, fileClient FileClient, onlineClient OnlineStatusClient, baseLog *slog.Logger) *UsersUsecaseImpl {
	return &UsersUsecaseImpl{
		log:          logger.Scope(baseLog, logger.LayerUsecase, logger.ModuleUser),
		usersRepo:    usersRepo,
		fileClient:   fileClient,
		onlineClient: onlineClient,
	}
}

func (uc *UsersUsecaseImpl) GetUsersList(ctx context.Context, requesterID uuid.UUID, limit int, offset int, nickname string) ([]models.UserSearchResult, error) {
	results, err := uc.usersRepo.GetUsersList(ctx, requesterID, limit, offset, nickname)
	if err != nil {
		return nil, err
	}
	if len(results) == 0 {
		return results, nil
	}

	fileIDs := make([]uuid.UUID, 0, len(results))
	seenFiles := make(map[uuid.UUID]struct{}, len(results))
	for i := range results {
		iconID := results[i].Profile.IconID
		if iconID == nil {
			continue
		}

		id := *iconID
		if _, exists := seenFiles[id]; exists {
			continue
		}
		seenFiles[id] = struct{}{}
		fileIDs = append(fileIDs, id)
	}

	if len(fileIDs) != 0 {
		files, err := uc.fileClient.GetFiles(ctx, fileIDs)
		if err != nil {
			uc.log.ErrorContext(ctx, "GetUsersList avatar lookup failed", logger.Error(err))
			return nil, err
		}

		for i := range results {
			iconID := results[i].Profile.IconID
			if iconID == nil {
				continue
			}
			if file := files[*iconID]; file != nil {
				results[i].Profile.AvatarURL = &file.URL
			}
		}
	}

	userIDs := make([]uuid.UUID, 0, len(results))
	for i := range results {
		userIDs = append(userIDs, results[i].Profile.UserID)
	}

	statuses, err := uc.onlineClient.GetOnlineStatus(ctx, userIDs)
	if err != nil {
		uc.log.ErrorContext(ctx, "GetUsersList online status failed", logger.Error(err))
		return nil, fmt.Errorf("%w: %w", models.ErrOnlineStatusUnavailable, err)
	}

	for i := range results {
		results[i].IsOnline = statuses[results[i].Profile.UserID]
	}
	return results, nil
}
