package profile

import (
	"context"
	"log/slog"
	"strings"
	"time"

	"github.com/go-park-mail-ru/2026_2_se7en/internal/auth/models"
	"github.com/go-park-mail-ru/2026_2_se7en/internal/infrastructure/http/observability/logger"
	"github.com/google/uuid"
)

type UpdateParams struct {
	Email       *string
	Nickname    *string
	FirstName   *string
	LastName    *string
	Bio         *string
	PhoneNumber *string
}

type ProfileUsecaseImpl struct {
	log *slog.Logger

	txManager   TxManager
	userRepo    UserRepository
	profileRepo ProfileRepository
	fileClient  FileClient
}

func NewProfileUsecase(txManager TxManager, userRepo UserRepository, profileRepo ProfileRepository, fileClient FileClient, baseLog *slog.Logger) *ProfileUsecaseImpl {
	return &ProfileUsecaseImpl{
		log:         logger.Scope(baseLog, logger.LayerUsecase, logger.ModuleProfile),
		txManager:   txManager,
		userRepo:    userRepo,
		profileRepo: profileRepo,
		fileClient:  fileClient,
	}
}

func (uc *ProfileUsecaseImpl) GetProfile(ctx context.Context, userID uuid.UUID) (*models.User, *models.Profile, error) {
	user, err := uc.userRepo.FindByID(ctx, userID)
	if err != nil {
		uc.log.ErrorContext(ctx, "GetProfile failed", logger.Error(err))
		return nil, nil, err
	}
	if user == nil {
		return nil, nil, models.ErrUserNotFound
	}

	profile, err := uc.profileRepo.FindByUserID(ctx, userID)
	if err != nil {
		uc.log.ErrorContext(ctx, "GetProfile failed", logger.Error(err))
		return nil, nil, err
	}
	if profile == nil {
		return nil, nil, models.ErrProfileNotFound
	}

	if profile.IconID != nil {
		files, err := uc.fileClient.GetFiles(
			ctx,
			[]uuid.UUID{*profile.IconID},
		)
		if err != nil {
			uc.log.ErrorContext(ctx, "GetProfile avatar lookup failed", logger.Error(err))
			return nil, nil, err
		}
		if file := files[*profile.IconID]; file != nil {
			profile.AvatarURL = &file.URL
		}
	}

	return user, profile, nil
}

func (uc *ProfileUsecaseImpl) GetAvatarContent(ctx context.Context, userID uuid.UUID) (*models.AvatarContent, error) {
	_, profile, err := uc.GetProfile(ctx, userID)
	if err != nil {
		return nil, err
	}
	if profile.IconID == nil {
		return nil, models.ErrFileNotCreated
	}
	return uc.fileClient.GetAvatarContent(ctx, *profile.IconID)
}

func (uc *ProfileUsecaseImpl) UpdateProfile(ctx context.Context, userID uuid.UUID, params UpdateParams) error {
	return uc.txManager.WithinTransaction(
		ctx,
		func(txCtx context.Context) error {
			user, err := uc.userRepo.FindByID(txCtx, userID)
			if err != nil {
				uc.log.ErrorContext(txCtx, "UpdateProfile failed", logger.Error(err))
				return err
			}
			if user == nil {
				return models.ErrUserNotFound
			}

			profile, err := uc.profileRepo.FindByUserID(txCtx, userID)
			if err != nil {
				uc.log.ErrorContext(txCtx, "UpdateProfile failed", logger.Error(err))
				return err
			}
			if profile == nil {
				return models.ErrProfileNotFound
			}

			if params.Email != nil && *params.Email != user.Email {
				if err := uc.userRepo.UpdateEmail(txCtx, userID, *params.Email); err != nil {
					uc.log.ErrorContext(txCtx, "UpdateProfile failed", logger.Error(err))
					return err
				}
			}

			if params.PhoneNumber != nil {
				if err := uc.userRepo.UpdatePhone(txCtx, userID, params.PhoneNumber); err != nil {
					uc.log.ErrorContext(txCtx, "UpdateProfile failed", logger.Error(err))
					return err
				}
			}

			nickname := profile.Nickname
			firstName := profile.FirstName
			lastName := profile.LastName
			bio := profile.Bio

			if params.Nickname != nil {
				nickname = *params.Nickname
			}
			if params.FirstName != nil {
				firstName = *params.FirstName
			}
			if params.LastName != nil {
				value := strings.TrimSpace(*params.LastName)
				if value == "" {
					lastName = nil
				} else {
					lastName = &value
				}
			}
			if params.Bio != nil {
				bio = params.Bio
			}

			return uc.profileRepo.Update(txCtx, profile.ID, nickname, firstName, lastName, bio)
		},
	)
}

func (uc *ProfileUsecaseImpl) UploadAvatar(ctx context.Context, userID uuid.UUID, upload *models.FileUpload) (*models.File, error) {
	profile, err := uc.profileRepo.FindByUserID(ctx, userID)
	if err != nil {
		uc.log.ErrorContext(ctx, "UploadAvatar failed", logger.Error(err))
		return nil, err
	}
	if profile == nil {
		return nil, models.ErrProfileNotFound
	}

	file, err := uc.fileClient.UploadAvatar(ctx, upload)
	if err != nil {
		uc.log.ErrorContext(ctx, "UploadAvatar failed", logger.Error(err))
		return nil, err
	}

	var previousFileID *uuid.UUID
	err = uc.txManager.WithinTransaction(
		ctx,
		func(txCtx context.Context) error {
			currentProfile, err := uc.profileRepo.FindByUserID(txCtx, userID)
			if err != nil {
				return err
			}
			if currentProfile == nil {
				return models.ErrProfileNotFound
			}
			previousFileID = currentProfile.IconID
			return uc.profileRepo.UpdateIcon(txCtx, currentProfile.ID, file.ID)
		},
	)
	if err != nil {
		cleanupCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()

		if cleanupErr := uc.fileClient.DeleteFile(cleanupCtx, file.ID); cleanupErr != nil {
			uc.log.ErrorContext(ctx, "UploadAvatar cleanup failed", logger.Error(cleanupErr))
		}
		uc.log.ErrorContext(ctx, "UploadAvatar failed", logger.Error(err))
		return nil, err
	}
	if previousFileID != nil && *previousFileID != file.ID {
		cleanupCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := uc.fileClient.DeleteFile(cleanupCtx, *previousFileID); err != nil {
			uc.log.WarnContext(ctx, "previous avatar cleanup failed", logger.Error(err))
		}
	}

	return file, nil
}
