package middleware

import (
	"context"

	"github.com/go-park-mail-ru/2026_2_se7en/internal/infrastructure/http/observability/logger"
	"github.com/google/uuid"
	"google.golang.org/grpc"
	"google.golang.org/grpc/metadata"
)

const requestIDMetadataKey = "x-request-id"

func RequestIDUnaryClientInterceptor(
	ctx context.Context,
	method string,
	req any,
	reply any,
	conn *grpc.ClientConn,
	invoker grpc.UnaryInvoker,
	opts ...grpc.CallOption,
) error {
	requestID, ok := logger.RequestIDFromContext(ctx)
	if ok {
		outgoing, _ := metadata.FromOutgoingContext(ctx)
		outgoing = outgoing.Copy()
		outgoing.Set(requestIDMetadataKey, requestID)
		ctx = metadata.NewOutgoingContext(ctx, outgoing)
	}

	return invoker(ctx, method, req, reply, conn, opts...)
}

func RequestIDUnaryServerInterceptor(ctx context.Context, req any, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (any, error) {
	requestID := ""

	if incoming, ok := metadata.FromIncomingContext(ctx); ok {
		values := incoming.Get(requestIDMetadataKey)
		if len(values) == 1 {
			requestID = values[0]
		}
	}

	if requestID == "" {
		requestID = uuid.NewString()
	}

	return handler(logger.WithRequestID(ctx, requestID), req)
}
