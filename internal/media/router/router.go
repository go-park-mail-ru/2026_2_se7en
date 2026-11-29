package router

import (
	"log/slog"
	"net/http"

	httpjson "github.com/go-park-mail-ru/2026_2_se7en/internal/infrastructure/http/json"
	httpmiddleware "github.com/go-park-mail-ru/2026_2_se7en/internal/infrastructure/http/middleware"
	mediahttp "github.com/go-park-mail-ru/2026_2_se7en/internal/media/delivery/http"
)

func New(uploadDir string, log *slog.Logger) http.Handler {
	mux := http.NewServeMux()
	health := func(w http.ResponseWriter, _ *http.Request) {
		httpjson.WriteJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	}
	mux.HandleFunc("GET /health", health)
	mux.HandleFunc("GET /api/v1/health", health)
	mediahttp.RegisterRoutes(mux, uploadDir)
	return httpmiddleware.RequestIDMiddleware(httpmiddleware.AccessLogMiddleware(mux, log))
}
