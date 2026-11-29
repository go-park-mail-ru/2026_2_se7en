package ws

import (
	"context"

	messengerv1 "github.com/go-park-mail-ru/2026_2_se7en/proto/messenger/v1"
	"github.com/google/uuid"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type Hub interface {
	IsOnline(userID uuid.UUID) bool
	DisconnectSession(sessionID uuid.UUID) uint32
}

type DeliveryGrpcImpl struct {
	messengerv1.UnimplementedWSServiceServer
	hub Hub
}

func NewWSDeliveryGrpcImpl(hub Hub) *DeliveryGrpcImpl {
	return &DeliveryGrpcImpl{hub: hub}
}

func (d *DeliveryGrpcImpl) GetOnlineStatus(_ context.Context, request *messengerv1.GetOnlineStatusRequest) (*messengerv1.GetOnlineStatusResponse, error) {
	if request == nil {
		return nil, status.Error(codes.InvalidArgument, "request is required")
	}

	response := &messengerv1.GetOnlineStatusResponse{
		UserStatuses: make([]*messengerv1.UserStatus, 0, len(request.GetUserIds())),
	}
	for _, rawID := range request.GetUserIds() {
		userID, err := uuid.Parse(rawID)
		if err != nil || userID == uuid.Nil {
			return nil, status.Error(codes.InvalidArgument, "user_ids must contain UUIDs")
		}
		response.UserStatuses = append(response.UserStatuses, &messengerv1.UserStatus{
			UserId:   userID.String(),
			IsOnline: d.hub.IsOnline(userID),
		})
	}
	return response, nil
}

func (d *DeliveryGrpcImpl) DisconnectSessionConnections(_ context.Context, request *messengerv1.DisconnectSessionConnectionsRequest) (*messengerv1.DisconnectSessionConnectionsResponse, error) {
	if request == nil {
		return nil, status.Error(codes.InvalidArgument, "request is required")
	}
	sessionID, err := uuid.Parse(request.GetSessionId())
	if err != nil || sessionID == uuid.Nil {
		return nil, status.Error(codes.InvalidArgument, "session_id must be a UUID")
	}
	return &messengerv1.DisconnectSessionConnectionsResponse{
		ClosedConnections: d.hub.DisconnectSession(sessionID),
	}, nil
}
