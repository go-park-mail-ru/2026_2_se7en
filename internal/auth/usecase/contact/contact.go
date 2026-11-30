package contact

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	"github.com/go-park-mail-ru/2026_2_se7en/internal/auth/models"
	"github.com/go-park-mail-ru/2026_2_se7en/internal/infrastructure/http/observability/logger"
	"github.com/google/uuid"
)

type ContactUsecaseImpl struct {
	log *slog.Logger

	contactRepo  ContactRepository
	userRepo     UserRepository
	fileClient   FileClient
	onlineClient OnlineStatusClient
}

func NewContactUsecase(
	contactRepo ContactRepository,
	userRepo UserRepository,
	fileClient FileClient,
	onlineClient OnlineStatusClient,
	baseLog *slog.Logger,
) *ContactUsecaseImpl {
	return &ContactUsecaseImpl{
		log:          logger.Scope(baseLog, logger.LayerUsecase, logger.ModuleContact),
		contactRepo:  contactRepo,
		userRepo:     userRepo,
		fileClient:   fileClient,
		onlineClient: onlineClient,
	}
}

func (uc *ContactUsecaseImpl) CreateContact(ctx context.Context, userID uuid.UUID, nickname string, pseudonym *string) error {
	profile, err := uc.userRepo.FindByNickname(ctx, nickname)
	if err != nil {
		uc.log.ErrorContext(ctx, "CreateContact failed", logger.Error(err))
		if errors.Is(err, models.ErrUserNotFound) {
			return models.ErrUserNotFound
		}
		return err
	}
	if profile == nil {
		return models.ErrUserNotFound
	}
	if profile.UserID == userID {
		return models.ErrCannotAddSelfAsContact
	}

	return uc.contactRepo.CreateContact(ctx, userID, profile.UserID, pseudonym)
}

func (uc *ContactUsecaseImpl) GetContactsList(ctx context.Context, userID uuid.UUID, limit int, offset int, q string) ([]models.Contact, error) {
	contacts, err := uc.contactRepo.GetContactsList(ctx, userID, limit, offset, q)
	if err != nil {
		return nil, err
	}
	if len(contacts) == 0 {
		return contacts, nil
	}

	fileIDs := make([]uuid.UUID, 0, len(contacts))
	seenFiles := make(map[uuid.UUID]struct{}, len(contacts))
	for i := range contacts {
		profile := contacts[i].Profile
		if profile == nil || profile.IconID == nil {
			continue
		}

		id := *profile.IconID
		if _, exists := seenFiles[id]; exists {
			continue
		}
		seenFiles[id] = struct{}{}
		fileIDs = append(fileIDs, id)
	}

	if len(fileIDs) != 0 {
		files, err := uc.fileClient.GetFiles(ctx, fileIDs)
		if err != nil {
			uc.log.ErrorContext(ctx, "GetContactsList avatar lookup failed", logger.Error(err))
			return nil, err
		}

		for i := range contacts {
			profile := contacts[i].Profile
			if profile == nil || profile.IconID == nil {
				continue
			}
			if file := files[*profile.IconID]; file != nil {
				profile.AvatarURL = &file.URL
			}
		}
	}

	userIDs := make([]uuid.UUID, 0, len(contacts))
	for i := range contacts {
		userIDs = append(userIDs, contacts[i].ContactUserID)
	}

	statuses, err := uc.onlineClient.GetOnlineStatus(ctx, userIDs)
	if err != nil {
		uc.log.ErrorContext(ctx, "GetContactsList online status failed", logger.Error(err))
		return nil, fmt.Errorf("%w: %w", models.ErrOnlineStatusUnavailable, err)
	}

	for i := range contacts {
		contacts[i].IsOnline = statuses[contacts[i].ContactUserID]
	}
	return contacts, nil
}

func (uc *ContactUsecaseImpl) DeleteContact(ctx context.Context, userID uuid.UUID, contactUserID uuid.UUID) error {
	err := uc.contactRepo.DeleteContact(ctx, userID, contactUserID)
	if err != nil {
		uc.log.ErrorContext(ctx, "DeleteContact failed", logger.Error(err))
		if errors.Is(err, models.ErrContactNotFound) {
			return models.ErrContactNotFound
		}
		return err
	}
	return nil
}
