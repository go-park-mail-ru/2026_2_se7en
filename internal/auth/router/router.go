package router

import (
	"log/slog"
	"net/http"

	fileclient "github.com/go-park-mail-ru/2026_2_se7en/internal/auth/client/file"
	wsclient "github.com/go-park-mail-ru/2026_2_se7en/internal/auth/client/ws"
	sessiongrpc "github.com/go-park-mail-ru/2026_2_se7en/internal/auth/delivery/grpc/session"
	usersgrpc "github.com/go-park-mail-ru/2026_2_se7en/internal/auth/delivery/grpc/users"
	authhttp "github.com/go-park-mail-ru/2026_2_se7en/internal/auth/delivery/http"
	authdelivery "github.com/go-park-mail-ru/2026_2_se7en/internal/auth/delivery/http/auth"
	contactdelivery "github.com/go-park-mail-ru/2026_2_se7en/internal/auth/delivery/http/contact"
	authmiddleware "github.com/go-park-mail-ru/2026_2_se7en/internal/auth/delivery/http/middleware"
	profiledelivery "github.com/go-park-mail-ru/2026_2_se7en/internal/auth/delivery/http/profile"
	registerdelivery "github.com/go-park-mail-ru/2026_2_se7en/internal/auth/delivery/http/register"
	usersdelivery "github.com/go-park-mail-ru/2026_2_se7en/internal/auth/delivery/http/users"
	contactrepo "github.com/go-park-mail-ru/2026_2_se7en/internal/auth/repository/contact"
	profilerepo "github.com/go-park-mail-ru/2026_2_se7en/internal/auth/repository/profile"
	registrationrepo "github.com/go-park-mail-ru/2026_2_se7en/internal/auth/repository/registration"
	sessionrepo "github.com/go-park-mail-ru/2026_2_se7en/internal/auth/repository/session"
	usersrepo "github.com/go-park-mail-ru/2026_2_se7en/internal/auth/repository/users"
	authusecase "github.com/go-park-mail-ru/2026_2_se7en/internal/auth/usecase/auth"
	contactusecase "github.com/go-park-mail-ru/2026_2_se7en/internal/auth/usecase/contact"
	profileusecase "github.com/go-park-mail-ru/2026_2_se7en/internal/auth/usecase/profile"
	registerusecase "github.com/go-park-mail-ru/2026_2_se7en/internal/auth/usecase/register"
	sessionusecase "github.com/go-park-mail-ru/2026_2_se7en/internal/auth/usecase/session"
	usersusecase "github.com/go-park-mail-ru/2026_2_se7en/internal/auth/usecase/users"
	grpcmiddleware "github.com/go-park-mail-ru/2026_2_se7en/internal/infrastructure/grpc/middleware"
	"github.com/go-park-mail-ru/2026_2_se7en/internal/infrastructure/http/csrf"
	httpmiddleware "github.com/go-park-mail-ru/2026_2_se7en/internal/infrastructure/http/middleware"
	"github.com/go-park-mail-ru/2026_2_se7en/internal/infrastructure/mail"
	"github.com/go-park-mail-ru/2026_2_se7en/internal/infrastructure/metrics"
	"github.com/go-park-mail-ru/2026_2_se7en/internal/infrastructure/postgres"
	"github.com/go-park-mail-ru/2026_2_se7en/internal/infrastructure/tx"
	authv1 "github.com/go-park-mail-ru/2026_2_se7en/proto/auth/v1"
	"google.golang.org/grpc"
)

func New(db *postgres.DB, mediaConnection, messengerConnection *grpc.ClientConn, origins []string, csrfTokens *csrf.HashToken, log *slog.Logger, mailSender *mail.Sender, loginNotifications authusecase.MailSender, options ...grpc.ServerOption) (http.Handler, *grpc.Server) {
	metrics := metrics.New("auth")

	profileRepository := profilerepo.NewProfileRepository(db.Pool(), log)
	sessionRepository := sessionrepo.NewSessionRepository(db.Pool(), log)
	contactRepository := contactrepo.NewContactRepository(db.Pool(), log)
	usersRepository := usersrepo.NewUsersRepository(db.Pool(), log)
	transactionManager := tx.NewManager(db.Pool(), log)

	fileClient := fileclient.NewFileClient(mediaConnection, log)
	wsClient := wsclient.NewWSClient(messengerConnection, log)
	authUC := authusecase.NewAuthUsecase(usersRepository, profileRepository, sessionRepository, loginNotifications, log)
	registerUC := registerusecase.NewRegisterUsecase(usersRepository, profileRepository, registrationrepo.New(db.Pool()), mailSender)
	profileUC := profileusecase.NewProfileUsecase(transactionManager, usersRepository, profileRepository, fileClient, log)
	contactUC := contactusecase.NewContactUsecase(contactRepository, profileRepository, fileClient, wsClient, log)
	usersUC := usersusecase.NewUsersUsecase(usersRepository, fileClient, wsClient, log)
	sessionUC := sessionusecase.NewUsecase(sessionRepository)

	csrfProtection := httpmiddleware.NewCSRFProtection(origins, csrfTokens, log)
	authorize := func(next http.Handler) http.Handler {
		return authmiddleware.NewAuthMiddleware(sessionRepository, csrfProtection.Handler(next), log)
	}
	apiMux := http.NewServeMux()
	authhttp.RegisterRoutes(apiMux, authhttp.RouterDependencies{
		AuthMiddleware: authorize,
		CSRFToken:      csrfProtection.Token,
		Logger:         log,
		Auth:           authdelivery.NewAuthDeliveryHttpImpl(authUC, wsClient, log),
		Register:       registerdelivery.NewRegisterDeliveryHttpImpl(registerUC),
		Contact:        contactdelivery.NewContactDeliveryHttpImpl(contactUC, log),
		Profile:        profiledelivery.NewProfileDeliveryHttpImpl(profileUC, log),
		Users:          usersdelivery.NewUsersDeliveryHttpImpl(usersUC, log),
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
	authv1.RegisterSessionServiceServer(grpcServer, sessiongrpc.NewSessionServer(sessionUC, log))
	authv1.RegisterUserServiceServer(grpcServer, usersgrpc.NewUsersDeliveryGrpcImpl(profileUC, log))
	return handler, grpcServer
}
