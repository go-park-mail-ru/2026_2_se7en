package router

import (
	"log/slog"
	"net/http"

	grpcmiddleware "github.com/go-park-mail-ru/2026_2_se7en/internal/infrastructure/grpc/middleware"
	httpmiddleware "github.com/go-park-mail-ru/2026_2_se7en/internal/infrastructure/http/middleware"
	"github.com/go-park-mail-ru/2026_2_se7en/internal/infrastructure/postgres"
	grpcfile "github.com/go-park-mail-ru/2026_2_se7en/internal/media/delivery/grpc/file"
	mediahttp "github.com/go-park-mail-ru/2026_2_se7en/internal/media/delivery/http"
	filerepo "github.com/go-park-mail-ru/2026_2_se7en/internal/media/repository/file"
	localfilerepo "github.com/go-park-mail-ru/2026_2_se7en/internal/media/repository/localfile"
	avatarusecase "github.com/go-park-mail-ru/2026_2_se7en/internal/media/usecase/avatar"
	fileusecase "github.com/go-park-mail-ru/2026_2_se7en/internal/media/usecase/file"
	mediav1 "github.com/go-park-mail-ru/2026_2_se7en/proto/media/v1"
	"google.golang.org/grpc"
)

func New(db *postgres.DB, uploadDir string, log *slog.Logger) (http.Handler, *grpc.Server) {
	fileRepository := filerepo.NewFileRepository(db.Pool(), log)
	storageRepository := localfilerepo.NewLocalFileRepository(uploadDir, log)
	fileUsecase := fileusecase.NewFileUsecase(fileRepository, storageRepository, log)
	avatarUsecase := avatarusecase.NewAvatarUsecase(fileUsecase, log)

	grpcServer := grpc.NewServer(grpc.MaxRecvMsgSize(6*1024*1024), grpc.UnaryInterceptor(grpcmiddleware.RequestIDUnaryServerInterceptor))
	mediav1.RegisterFileServiceServer(grpcServer, grpcfile.NewFileDeliveryGrpcImpl(avatarUsecase, fileUsecase, log))
	mux := http.NewServeMux()
	mediahttp.RegisterRoutes(mux, uploadDir)
	handler := httpmiddleware.RequestIDMiddleware(httpmiddleware.AccessLogMiddleware(mux, log))
	return handler, grpcServer
}
