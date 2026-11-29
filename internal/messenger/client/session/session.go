package session

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/go-park-mail-ru/2026_2_se7en/internal/infrastructure/http/observability/logger"
	"github.com/go-park-mail-ru/2026_2_se7en/internal/messenger/models"
	authv1 "github.com/go-park-mail-ru/2026_2_se7en/proto/auth/v1"
	"github.com/google/uuid"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

const checkSessionTimeout = 3 * time.Second

type SessionClientImpl struct {
	log    *slog.Logger
	client authv1.SessionServiceClient
}

func NewSessionClient(connection grpc.ClientConnInterface, baseLog *slog.Logger) *SessionClientImpl {
	return &SessionClientImpl{
		log:    logger.Scope(baseLog, logger.LayerClient, logger.ModuleSession),
		client: authv1.NewSessionServiceClient(connection),
	}
}

func (c *SessionClientImpl) CheckSession(ctx context.Context, sessionID uuid.UUID, extendTTL bool) (uuid.UUID, time.Time, error) {
	callCtx, cancel := context.WithTimeout(ctx, checkSessionTimeout)
	defer cancel()

	response, err := c.client.CheckSession(
		callCtx,
		&authv1.CheckSessionRequest{
			SessionId:        sessionID.String(),
			ExtendSessionTtl: extendTTL,
		},
	)
	if err != nil {
		if errors.Is(ctx.Err(), context.Canceled) {
			return uuid.Nil, time.Time{}, ctx.Err()
		}

		switch status.Code(err) {
		case codes.Unauthenticated, codes.InvalidArgument:
			return uuid.Nil, time.Time{},
				models.ErrSessionNotFound

		case codes.Unavailable:
			c.log.ErrorContext(ctx, "auth service unavailable", logger.Error(err))
			return uuid.Nil, time.Time{},
				fmt.Errorf("%w: %v", models.ErrSessionServiceUnavailable, err)

		case codes.DeadlineExceeded:
			c.log.ErrorContext(ctx, "auth session check timed out", logger.Error(err))
			return uuid.Nil, time.Time{},
				fmt.Errorf("%w: %v", models.ErrSessionCheckTimeout, err)

		default:
			if errors.Is(callCtx.Err(), context.DeadlineExceeded) {
				return uuid.Nil, time.Time{},
					fmt.Errorf("%w: %v", models.ErrSessionCheckTimeout, err)
			}
			c.log.ErrorContext(ctx, "CheckSession failed", logger.Error(err))
			return uuid.Nil, time.Time{},
				fmt.Errorf("auth CheckSession: %w", err)
		}
	}

	if response == nil || response.GetExpiresAt() == nil {
		return uuid.Nil, time.Time{},
			errors.New("auth returned incomplete session data")
	}

	userID, err := uuid.Parse(response.GetUserId())
	if err != nil || userID == uuid.Nil {
		return uuid.Nil, time.Time{},
			errors.New("auth returned invalid user_id")
	}
	if err := response.GetExpiresAt().CheckValid(); err != nil {
		return uuid.Nil, time.Time{},
			fmt.Errorf("auth returned invalid expires_at: %w", err)
	}

	return userID, response.GetExpiresAt().AsTime(), nil
}
