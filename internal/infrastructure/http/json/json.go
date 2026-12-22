package httpjson

import (
	"log/slog"
	"net/http"

	"github.com/mailru/easyjson"

	"github.com/go-park-mail-ru/2026_2_se7en/internal/infrastructure/http/httperrors"
	"github.com/go-park-mail-ru/2026_2_se7en/internal/infrastructure/http/observability/logger"
)

type Validatable interface {
	IsValid() []httperrors.ErrorDetail
}

type Handler[T any] func(w http.ResponseWriter, r *http.Request, req *T) *httperrors.HTTPError

type requestPointer[T any] interface {
	*T
	easyjson.Unmarshaler
}

type JSONDecoder[T any, P requestPointer[T]] struct {
	log *slog.Logger

	handler Handler[T]
}

func (d *JSONDecoder[T, P]) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	var req T

	if r.Body == nil {
		httperrors.WriteError(w, httperrors.NewBadRequest("Request body is empty", nil))
		return
	}
	defer func() { _ = r.Body.Close() }()

	if err := easyjson.UnmarshalFromReader(r.Body, P(&req)); err != nil {
		d.log.WarnContext(r.Context(), "invalid request JSON", logger.Error(err))

		httperrors.WriteError(w, httperrors.NewBadRequest("Invalid JSON format", nil))
		return
	}

	if v, ok := any(&req).(Validatable); ok {
		if details := v.IsValid(); len(details) > 0 {
			d.log.WarnContext(r.Context(), "request validation failed")
			httperrors.WriteError(w, httperrors.NewBadRequest("Validation failed", details))
			return
		}
	}

	if appErr := d.handler(w, r, &req); appErr != nil {
		level := slog.LevelError
		if appErr.Status < http.StatusInternalServerError {
			level = slog.LevelWarn
		}
		d.log.LogAttrs(r.Context(), level, "request failed", logger.Error(appErr))

		httperrors.WriteError(w, appErr)
	}
}

func NewJSONDecoder[T any, P requestPointer[T]](handler Handler[T], baseLog *slog.Logger) http.Handler {
	return &JSONDecoder[T, P]{
		log: logger.Scope(baseLog, logger.LayerTools, logger.ModuleJSON),

		handler: handler,
	}
}

func WriteJSON(w http.ResponseWriter, status int, v easyjson.Marshaler) {
	data, err := easyjson.Marshal(v)
	if err != nil {
		httperrors.WriteError(w, httperrors.NewInternalError("JSON encoding failed", err))
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_, _ = w.Write(data)
}

//easyjson:json
type HealthResponse struct {
	Status string `json:"status"`
}

//easyjson:json
type CSRFResponse struct {
	Token string `json:"csrf_token"`
}
