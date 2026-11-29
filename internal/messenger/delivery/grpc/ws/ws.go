package ws

import (
	"context"
	"log/slog"

	"github.com/go-park-mail-ru/2026_2_se7en/internal/infrastructure/http/observability/logger"
	messengerv1 "github.com/go-park-mail-ru/2026_2_se7en/proto/messenger/v1"
	"github.com/google/uuid"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

const maxUserIDs = 100

type WSDeliveryGrpcImpl struct {
	messengerv1.UnimplementedWSServiceServer
	log *slog.Logger
	hub Hub
}

func NewWSDeliveryGrpcImpl(hub Hub, baseLog *slog.Logger) *WSDeliveryGrpcImpl {
	return &WSDeliveryGrpcImpl{
		log: logger.Scope(baseLog, logger.LayerDelivery, logger.ModuleWebSocket),
		hub: hub,
	}
}

func (d *WSDeliveryGrpcImpl) GetOnlineStatus(ctx context.Context, request *messengerv1.GetOnlineStatusRequest) (*messengerv1.GetOnlineStatusResponse, error) {
	if request == nil || len(request.GetUserIds()) > maxUserIDs {
		return nil, status.Error(codes.InvalidArgument, "invalid user_ids")
	}
	response := &messengerv1.GetOnlineStatusResponse{
		UserStatuses: make([]*messengerv1.UserStatus, 0, len(request.GetUserIds())),
	}
	for _, rawID := range request.GetUserIds() {
		if err := ctx.Err(); err != nil {
			return nil, status.FromContextError(err).Err()
		}
		id, err := uuid.Parse(rawID)
		if err != nil || id == uuid.Nil {
			return nil, status.Error(codes.InvalidArgument, "user_id must be a UUID")
		}
		response.UserStatuses = append(response.UserStatuses, &messengerv1.UserStatus{
			UserId:   id.String(),
			IsOnline: d.hub.IsOnline(id),
		})
	}
	return response, nil
}

func (d *WSDeliveryGrpcImpl) DisconnectSessionConnections(ctx context.Context, request *messengerv1.DisconnectSessionConnectionsRequest) (*messengerv1.DisconnectSessionConnectionsResponse, error) {
	if request == nil {
		return nil, status.Error(codes.InvalidArgument, "session_id is required")
	}
	id, err := uuid.Parse(request.GetSessionId())
	if err != nil || id == uuid.Nil {
		return nil, status.Error(codes.InvalidArgument, "session_id must be a UUID")
	}
	if err := ctx.Err(); err != nil {
		return nil, status.FromContextError(err).Err()
	}
	closed := d.hub.DisconnectSession(id)
	d.log.DebugContext(ctx, "session connections disconnected", "closed_connections", closed)
	return &messengerv1.DisconnectSessionConnectionsResponse{ClosedConnections: closed}, nil
}
