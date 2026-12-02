package ws

import (
	"context"
	"log/slog"
	"time"

	"github.com/go-park-mail-ru/2026_2_se7en/internal/infrastructure/http/observability/logger"
	messengerv1 "github.com/go-park-mail-ru/2026_2_se7en/proto/messenger/v1"
	"github.com/google/uuid"
	"google.golang.org/grpc"
)

const callTimeout = 2 * time.Second

type WSClientImpl struct {
	log    *slog.Logger
	client messengerv1.WSServiceClient
}

func NewWSClient(connection grpc.ClientConnInterface, baseLog *slog.Logger) *WSClientImpl {
	return &WSClientImpl{
		log:    logger.Scope(baseLog, logger.LayerClient, logger.ModuleWebSocket),
		client: messengerv1.NewWSServiceClient(connection),
	}
}

func (c *WSClientImpl) GetOnlineStatus(ctx context.Context, userIDs []uuid.UUID) (map[uuid.UUID]bool, error) {
	result := make(map[uuid.UUID]bool, len(userIDs))
	if len(userIDs) == 0 {
		return result, nil
	}

	rawIDs := make([]string, 0, len(userIDs))
	for _, id := range userIDs {
		rawIDs = append(rawIDs, id.String())
	}

	callCtx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()

	response, err := c.client.GetOnlineStatus(
		callCtx,
		&messengerv1.GetOnlineStatusRequest{
			UserIds: rawIDs,
		},
	)
	if err != nil {
		c.log.ErrorContext(ctx, "GetOnlineStatus failed", logger.Error(err))
		return nil, err
	}

	for _, userStatus := range response.GetUserStatuses() {
		id, err := uuid.Parse(userStatus.GetUserId())
		if err != nil {
			c.log.WarnContext(ctx, "GetOnlineStatus returned invalid user ID")
			continue
		}
		result[id] = userStatus.GetIsOnline()
	}
	return result, nil
}

func (c *WSClientImpl) DisconnectSession(sessionID uuid.UUID) {
	ctx, cancel := context.WithTimeout(context.Background(), callTimeout)
	defer cancel()

	_, err := c.client.DisconnectSessionConnections(
		ctx,
		&messengerv1.DisconnectSessionConnectionsRequest{
			SessionId: sessionID.String(),
		},
	)
	if err != nil {
		c.log.ErrorContext(ctx, "DisconnectSession failed", logger.Error(err))
	}
}
