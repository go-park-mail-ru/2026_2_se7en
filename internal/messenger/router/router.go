package router

import (
	"log/slog"
	"net/http"

	grpcmiddleware "github.com/go-park-mail-ru/2026_2_se7en/internal/infrastructure/grpc/middleware"
	"github.com/go-park-mail-ru/2026_2_se7en/internal/infrastructure/http/csrf"
	httpmiddleware "github.com/go-park-mail-ru/2026_2_se7en/internal/infrastructure/http/middleware"
	"github.com/go-park-mail-ru/2026_2_se7en/internal/infrastructure/metrics"
	"github.com/go-park-mail-ru/2026_2_se7en/internal/infrastructure/postgres"
	fileclient "github.com/go-park-mail-ru/2026_2_se7en/internal/messenger/client/file"
	sessionclient "github.com/go-park-mail-ru/2026_2_se7en/internal/messenger/client/session"
	userclient "github.com/go-park-mail-ru/2026_2_se7en/internal/messenger/client/user"
	grpcws "github.com/go-park-mail-ru/2026_2_se7en/internal/messenger/delivery/grpc/ws"
	messengerhttp "github.com/go-park-mail-ru/2026_2_se7en/internal/messenger/delivery/http"
	chatdelivery "github.com/go-park-mail-ru/2026_2_se7en/internal/messenger/delivery/http/chat"
	authmiddleware "github.com/go-park-mail-ru/2026_2_se7en/internal/messenger/delivery/http/middleware"
	"github.com/go-park-mail-ru/2026_2_se7en/internal/messenger/delivery/http/ws"
	chatrepo "github.com/go-park-mail-ru/2026_2_se7en/internal/messenger/repository/chat"
	chatusecase "github.com/go-park-mail-ru/2026_2_se7en/internal/messenger/usecase/chat"
	messengerv1 "github.com/go-park-mail-ru/2026_2_se7en/proto/messenger/v1"
	"google.golang.org/grpc"
)

func New(db *postgres.DB, authConnection, mediaConnection *grpc.ClientConn, origins []string, csrfTokens *csrf.HashToken, log *slog.Logger, options ...grpc.ServerOption) (http.Handler, *grpc.Server, *ws.Hub) {
	metrics := metrics.New("messenger")

	chatUC := chatusecase.NewChatUsecase(
		chatrepo.NewChatRepository(db.Pool(), log),
		userclient.NewUserClient(authConnection, log),
		fileclient.NewFileClient(mediaConnection, log),
		log,
	)
	sessionClient := sessionclient.NewSessionClient(authConnection, log)
	hub := ws.NewHub(log)
	csrfProtection := httpmiddleware.NewCSRFProtection(origins, csrfTokens, log)
	authorize := func(next http.Handler) http.Handler {
		return authmiddleware.NewAuthMiddleware(sessionClient, csrfProtection.Handler(next), log)
	}
	apiMux := http.NewServeMux()
	messengerhttp.RegisterRoutes(apiMux, messengerhttp.RouterDependencies{
		AuthMiddleware: authorize,
		Logger:         log,
		Chat:           chatdelivery.NewChatDeliveryHttpImpl(chatUC, hub, log),
		WebSocket:      chatdelivery.NewWSHandler(hub, chatUC, origins, log),
	})
	rootMux := http.NewServeMux()
	rootMux.Handle("/api/v1/", http.StripPrefix("/api/v1", apiMux))
	rootMux.Handle("/", apiMux)
	rootMux.Handle("/metrics", metrics.Handler())
	handler := httpmiddleware.RequestIDMiddleware(httpmiddleware.AccessLogMiddleware(
		metrics.HTTPMiddleware(csrfProtection.CheckOrigin(rootMux)), log))
	grpcServer := grpc.NewServer(append([]grpc.ServerOption{
		grpc.ChainUnaryInterceptor(
			grpcmiddleware.RequestIDUnaryServerInterceptor,
			metrics.UnaryServerInterceptor(),
		),
	}, options...)...)
	messengerv1.RegisterWSServiceServer(grpcServer, grpcws.NewWSDeliveryGrpcImpl(hub, log))
	return handler, grpcServer, hub
}
