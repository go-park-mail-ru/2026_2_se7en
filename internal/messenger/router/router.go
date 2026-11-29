package router

import (
	"log/slog"
	"net/http"

	grpcmiddleware "github.com/go-park-mail-ru/2026_2_se7en/internal/infrastructure/grpc/middleware"
	"github.com/go-park-mail-ru/2026_2_se7en/internal/infrastructure/http/csrf"
	httpjson "github.com/go-park-mail-ru/2026_2_se7en/internal/infrastructure/http/json"
	httpmiddleware "github.com/go-park-mail-ru/2026_2_se7en/internal/infrastructure/http/middleware"
	"github.com/go-park-mail-ru/2026_2_se7en/internal/infrastructure/postgres"
	"github.com/go-park-mail-ru/2026_2_se7en/internal/media/repository/avatar"
	mediaavatar "github.com/go-park-mail-ru/2026_2_se7en/internal/media/usecase/avatar"
	"github.com/go-park-mail-ru/2026_2_se7en/internal/messenger/delivery/grpc/ws"
	messengerhttp "github.com/go-park-mail-ru/2026_2_se7en/internal/messenger/delivery/http"
	chatdelivery "github.com/go-park-mail-ru/2026_2_se7en/internal/messenger/delivery/http/chat"
	"github.com/go-park-mail-ru/2026_2_se7en/internal/messenger/delivery/http/middleware"
	wsdelivery "github.com/go-park-mail-ru/2026_2_se7en/internal/messenger/delivery/http/ws"
	chatrepo "github.com/go-park-mail-ru/2026_2_se7en/internal/messenger/repository/chat"
	chatuses "github.com/go-park-mail-ru/2026_2_se7en/internal/messenger/usecase/chat"
	authv1 "github.com/go-park-mail-ru/2026_2_se7en/proto/auth/v1"
	messengerv1 "github.com/go-park-mail-ru/2026_2_se7en/proto/messenger/v1"
	"google.golang.org/grpc"
)

func New(db *postgres.DB, sessionChecker authv1.SessionServiceClient, origins []string, csrfTokens *csrf.HashToken, log *slog.Logger) (http.Handler, *wsdelivery.Hub, *grpc.Server) {
	hub := wsdelivery.NewHub(log)
	chatRepository := chatrepo.NewChatRepository(db.Pool(), log)
	avatarRepository := avatar.NewAvatarRepository(log)
	avatarUsecase := mediaavatar.NewAvatarUsecase(avatarRepository, log)
	chatUsecase := chatuses.NewChatUsecase(chatRepository, avatarUsecase, log)
	chatHandler := chatdelivery.NewChatDelivery(chatUsecase, hub, log)
	wsHandler := chatdelivery.NewWSHandler(hub, chatUsecase, origins, log)

	csrfProtection := httpmiddleware.NewCSRFProtection(origins, csrfTokens, log)
	authorize := func(next http.Handler) http.Handler {
		return middleware.NewAuthMiddleware(sessionChecker, csrfProtection.Handler(next), log)
	}
	apiMux := http.NewServeMux()
	apiMux.HandleFunc("GET /health", func(w http.ResponseWriter, _ *http.Request) {
		httpjson.WriteJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})
	apiMux.Handle("GET /csrf", authorize(http.HandlerFunc(csrfProtection.Token)))
	messengerhttp.RegisterRoutes(apiMux, messengerhttp.RouterDependencies{
		AuthMiddleware: authorize,
		Logger:         log,
		Chat:           chatHandler,
		WebSocket:      wsHandler,
	})

	rootMux := http.NewServeMux()
	health := func(w http.ResponseWriter, _ *http.Request) {
		httpjson.WriteJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	}
	rootMux.HandleFunc("GET /health", health)
	rootMux.Handle("/api/v1/", csrfProtection.CheckOrigin(http.StripPrefix("/api/v1", apiMux)))
	rootMux.Handle("/uploads/", http.StripPrefix("/uploads/", http.FileServer(http.Dir("./uploads"))))
	handler := httpmiddleware.RequestIDMiddleware(httpmiddleware.AccessLogMiddleware(rootMux, log))

	grpcServer := grpc.NewServer(grpc.UnaryInterceptor(grpcmiddleware.RequestIDUnaryServerInterceptor))
	messengerv1.RegisterWSServiceServer(grpcServer, ws.NewWSDeliveryGrpcImpl(hub))
	return handler, hub, grpcServer
}
