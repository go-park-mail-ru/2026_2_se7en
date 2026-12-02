package user

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/go-park-mail-ru/2026_2_se7en/internal/infrastructure/http/observability/logger"
	"github.com/go-park-mail-ru/2026_2_se7en/internal/messenger/models"
	authv1 "github.com/go-park-mail-ru/2026_2_se7en/proto/auth/v1"
	"github.com/google/uuid"
	"google.golang.org/grpc"
)

const (
	maxUserIDs  = 100
	callTimeout = 5 * time.Second
)

type UserClientImpl struct {
	log    *slog.Logger
	client authv1.UserServiceClient
}

func NewUserClient(connection grpc.ClientConnInterface, baseLog *slog.Logger) *UserClientImpl {
	return &UserClientImpl{
		log:    logger.Scope(baseLog, logger.LayerClient, logger.ModuleUser),
		client: authv1.NewUserServiceClient(connection),
	}
}

func (c *UserClientImpl) GetProfiles(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]*models.MemberProfile, error) {
	profiles := make(map[uuid.UUID]*models.MemberProfile, len(ids))
	if len(ids) == 0 {
		return profiles, nil
	}
	if len(ids) > maxUserIDs {
		return nil, errors.New("too many user IDs")
	}

	rawIDs := make([]string, 0, len(ids))
	for _, id := range ids {
		rawIDs = append(rawIDs, id.String())
	}

	callCtx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()

	response, err := c.client.GetProfiles(
		callCtx,
		&authv1.GetProfilesRequest{UserIds: rawIDs},
	)
	if err != nil {
		c.log.ErrorContext(ctx, "GetProfiles failed", logger.Error(err))
		return nil, err
	}
	if response == nil {
		return nil, errors.New("user service returned no response")
	}

	for _, rawProfile := range response.GetProfiles() {
		profile, err := UserProfileToModel(rawProfile)
		if err != nil {
			c.log.ErrorContext(ctx, "GetProfiles returned invalid profile", logger.Error(err))
			return nil, err
		}
		profiles[profile.UserID] = profile
	}

	return profiles, nil
}

func (c *UserClientImpl) FilterIDByQuery(ctx context.Context, ids []uuid.UUID, query string) ([]uuid.UUID, error) {
	if len(ids) == 0 {
		return []uuid.UUID{}, nil
	}
	if len(ids) > maxUserIDs {
		return nil, errors.New("too many user IDs")
	}

	rawIDs := make([]string, 0, len(ids))
	for _, id := range ids {
		rawIDs = append(rawIDs, id.String())
	}

	callCtx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()

	response, err := c.client.FilterIDByQuery(
		callCtx,
		&authv1.FilterIDByQueryRequest{
			RawUserIds: rawIDs,
			Query:      query,
		},
	)
	if err != nil {
		c.log.ErrorContext(ctx, "FilterIDByQuery failed", logger.Error(err))
		return nil, err
	}
	if response == nil {
		return nil, errors.New("user service returned no response")
	}

	filtered := make([]uuid.UUID, 0, len(response.GetFilteredUserIds()))
	for _, rawID := range response.GetFilteredUserIds() {
		id, err := uuid.Parse(rawID)
		if err != nil {
			return nil, err
		}
		filtered = append(filtered, id)
	}

	return filtered, nil
}
