package session

import (
	"context"
	"errors"
	"log/slog"

	"github.com/go-park-mail-ru/2026_2_se7en/internal/auth/models"
	"github.com/go-park-mail-ru/2026_2_se7en/internal/infrastructure/grpc/grpcerrors"
	"github.com/go-park-mail-ru/2026_2_se7en/internal/infrastructure/http/observability/logger"
	authv1 "github.com/go-park-mail-ru/2026_2_se7en/proto/auth/v1"
	"github.com/google/uuid"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type SessionDeliveryGrpcImpl struct {
	authv1.UnimplementedSessionServiceServer

	log            *slog.Logger
	sessionUsecase SessionUsecase
}

func NewSessionServer(sessionUsecase SessionUsecase, baseLog *slog.Logger) *SessionDeliveryGrpcImpl {
	return &SessionDeliveryGrpcImpl{
		log:            logger.Scope(baseLog, logger.LayerDelivery, logger.ModuleSession),
		sessionUsecase: sessionUsecase,
	}
}

func (d *SessionDeliveryGrpcImpl) CheckSession(ctx context.Context, request *authv1.CheckSessionRequest) (*authv1.CheckSessionResponse, error) {
	if request == nil || request.GetSessionId() == "" {
		return nil, status.Error(codes.InvalidArgument, "session_id is required")
	}

	sessionID, err := uuid.Parse(request.GetSessionId())
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, "session_id must be a UUID")
	}

	sessionUser, err := d.sessionUsecase.CheckSession(ctx, sessionID, request.GetExtendSessionTtl())
	if err != nil {
		if errors.Is(err, models.ErrSessionNotFound) {
			d.log.DebugContext(ctx, "session expired or not found")
			return nil, grpcerrors.ToStatus(err, "could not check session", grpcerrors.Rule{Target: models.ErrSessionNotFound, Code: codes.Unauthenticated, Message: "invalid or expired session"})
		}

		d.log.ErrorContext(ctx, "CheckSession failed", logger.Error(err))
		return nil, grpcerrors.ToStatus(err, "could not check session")
	}

	if sessionUser == nil || sessionUser.UserID == uuid.Nil || sessionUser.ExpiresAt.IsZero() {
		d.log.ErrorContext(ctx, "CheckSession returned incomplete session data")
		return nil, status.Error(codes.Internal, "incomplete session data")
	}

	return ModelToCheckSessionResponse(sessionUser), nil
}
