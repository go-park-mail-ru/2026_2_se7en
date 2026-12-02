package users

import (
	"context"
	"errors"
	"log/slog"
	"strings"

	"github.com/go-park-mail-ru/2026_2_se7en/internal/auth/models"
	"github.com/go-park-mail-ru/2026_2_se7en/internal/infrastructure/grpc/grpcerrors"
	"github.com/go-park-mail-ru/2026_2_se7en/internal/infrastructure/http/observability/logger"
	authv1 "github.com/go-park-mail-ru/2026_2_se7en/proto/auth/v1"
	"github.com/google/uuid"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

const maxProfileIDs = 100

type ProfileUsecase interface {
	GetProfile(ctx context.Context, userID uuid.UUID) (*models.User, *models.Profile, error)
}

type UsersDeliveryGrpcImpl struct {
	authv1.UnimplementedUserServiceServer

	log     *slog.Logger
	profile ProfileUsecase
}

func NewUsersDeliveryGrpcImpl(profile ProfileUsecase, baseLog *slog.Logger) *UsersDeliveryGrpcImpl {
	return &UsersDeliveryGrpcImpl{
		log:     logger.Scope(baseLog, logger.LayerDelivery, logger.ModuleUser),
		profile: profile,
	}
}

func (d *UsersDeliveryGrpcImpl) GetProfiles(ctx context.Context, request *authv1.GetProfilesRequest) (*authv1.GetProfilesResponse, error) {
	if request == nil {
		return nil, status.Error(codes.InvalidArgument, "request is required")
	}
	if len(request.GetUserIds()) > maxProfileIDs {
		return nil, status.Error(codes.InvalidArgument, "too many user_ids")
	}

	response := &authv1.GetProfilesResponse{
		Profiles: make([]*authv1.UserProfile, 0, len(request.GetUserIds())),
	}
	seen := make(map[uuid.UUID]struct{}, len(request.GetUserIds()))

	for _, rawID := range request.GetUserIds() {
		id, err := uuid.Parse(rawID)
		if err != nil {
			return nil, status.Error(codes.InvalidArgument, "user_id must be a UUID")
		}
		if _, exists := seen[id]; exists {
			continue
		}
		seen[id] = struct{}{}

		_, profile, err := d.profile.GetProfile(ctx, id)
		if errors.Is(err, models.ErrUserNotFound) || errors.Is(err, models.ErrProfileNotFound) {
			continue
		}
		if err != nil {
			d.log.ErrorContext(ctx, "GetProfiles failed", logger.Error(err))
			return nil, grpcerrors.ToStatus(err, "could not get profiles")
		}

		response.Profiles = append(response.Profiles, ModelToUserProfile(profile))
	}

	return response, nil
}

func (d *UsersDeliveryGrpcImpl) FilterIDByQuery(ctx context.Context, request *authv1.FilterIDByQueryRequest) (*authv1.FilterIDByQueryResponse, error) {
	if request == nil {
		return nil, status.Error(codes.InvalidArgument, "request is required")
	}
	if len(request.GetRawUserIds()) > maxProfileIDs {
		return nil, status.Error(codes.InvalidArgument, "too many raw_user_ids")
	}

	query := strings.ToLower(strings.TrimSpace(request.GetQuery()))
	response := &authv1.FilterIDByQueryResponse{
		FilteredUserIds: make([]string, 0, len(request.GetRawUserIds())),
	}
	seen := make(map[uuid.UUID]struct{}, len(request.GetRawUserIds()))

	for _, rawID := range request.GetRawUserIds() {
		id, err := uuid.Parse(rawID)
		if err != nil {
			return nil, status.Error(codes.InvalidArgument, "user_id must be a UUID")
		}
		if _, exists := seen[id]; exists {
			continue
		}
		seen[id] = struct{}{}

		_, profile, err := d.profile.GetProfile(ctx, id)
		if errors.Is(err, models.ErrUserNotFound) || errors.Is(err, models.ErrProfileNotFound) {
			continue
		}
		if err != nil {
			d.log.ErrorContext(ctx, "FilterIDByQuery failed", logger.Error(err))
			return nil, grpcerrors.ToStatus(err, "could not filter user IDs")
		}

		name := profile.FirstName
		if profile.LastName != nil {
			name += " " + *profile.LastName
		}
		if strings.Contains(strings.ToLower(profile.Nickname), query) ||
			strings.Contains(strings.ToLower(strings.TrimSpace(name)), query) {
			response.FilteredUserIds = append(response.FilteredUserIds, id.String())
		}
	}

	return response, nil
}
