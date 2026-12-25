package chat

import (
	"context"
	"errors"
	"io"
	"mime"
	"net/http"
	"path/filepath"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/go-park-mail-ru/2026_2_se7en/internal/infrastructure/http/httperrors"
	httpjson "github.com/go-park-mail-ru/2026_2_se7en/internal/infrastructure/http/json"
	"github.com/go-park-mail-ru/2026_2_se7en/internal/infrastructure/http/middleware"
	"github.com/go-park-mail-ru/2026_2_se7en/internal/messenger/models"
	chatrepo "github.com/go-park-mail-ru/2026_2_se7en/internal/messenger/repository/chat"
	"github.com/google/uuid"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type AttachmentFiles interface {
	UploadAttachment(context.Context, uuid.UUID, string, io.Reader) (models.Attachment, error)
	ReadAttachment(context.Context, uuid.UUID, bool, int64, int64, io.Writer) error
	RemoveAttachment(context.Context, uuid.UUID) error
	VoiceTranscription(context.Context, uuid.UUID, bool) (models.VoiceTranscription, error)
}

func (d *ChatDeliveryHttpImpl) SetAttachmentServices(repo *chatrepo.ChatRepositoryImpl, files AttachmentFiles) {
	d.attachments, d.attachmentFiles = repo, files
}

func attachmentError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, chatrepo.ErrAttachmentConflict):
		httpjson.WriteJSON(w, http.StatusConflict, httperrors.ErrorResponse{Code: "attachment_conflict", Message: "Конфликт загрузки или превышена квота"})
	case status.Code(err) == codes.InvalidArgument:
		httperrors.WriteError(w, httperrors.NewBadRequest("Неподдерживаемый или повреждённый файл", nil))
	case status.Code(err) == codes.ResourceExhausted:
		httpjson.WriteJSON(w, http.StatusRequestEntityTooLarge, httperrors.ErrorResponse{Code: "file_too_large", Message: "Файл слишком большой"})
	default:
		httperrors.WriteError(w, mapChatError(err))
	}
}

func attachmentActor(w http.ResponseWriter, r *http.Request) (uuid.UUID, uuid.UUID, bool) {
	user, ok := middleware.UserIDFromContext(r.Context())
	if !ok {
		httperrors.WriteError(w, httperrors.NewUnauthorized("Authorization required"))
		return uuid.Nil, uuid.Nil, false
	}
	chat, err := uuid.Parse(r.PathValue("id"))
	if err != nil || chat == uuid.Nil {
		httperrors.WriteError(w, httperrors.NewBadRequest("Invalid chat ID", nil))
		return uuid.Nil, uuid.Nil, false
	}
	return user, chat, true
}

func (d *ChatDeliveryHttpImpl) HandleUploadAttachment(w http.ResponseWriter, r *http.Request) {
	user, chat, ok := attachmentActor(w, r)
	if !ok {
		return
	}
	controller := http.NewResponseController(w)
	deadline := time.Now().Add(5 * time.Minute)
	_ = controller.SetReadDeadline(deadline)
	_ = controller.SetWriteDeadline(deadline)
	ctx, cancel := context.WithDeadline(r.Context(), deadline)
	defer cancel()
	id := uuid.New()
	if err := d.attachments.ReserveAttachment(ctx, user, chat, id); err != nil {
		attachmentError(w, err)
		return
	}
	completed := false
	defer func() {
		if !completed {
			cleanup, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			defer cancel()
			d.attachments.ExpireAttachment(cleanup, id)
		}
	}()
	r.Body = http.MaxBytesReader(w, r.Body, (100<<20)+(64<<10))
	multipart, err := r.MultipartReader()
	if err != nil {
		httperrors.WriteError(w, httperrors.NewBadRequest("Ожидается multipart-файл", nil))
		return
	}
	part, err := multipart.NextPart()
	if err != nil || part.FormName() != "file" || part.FileName() == "" {
		httperrors.WriteError(w, httperrors.NewBadRequest("Выберите один файл", nil))
		return
	}
	name := filepath.Base(strings.ReplaceAll(part.FileName(), "\\", "/"))
	name = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, name)
	if name == "." || name == "" || len(name) > 255 {
		httperrors.WriteError(w, httperrors.NewBadRequest("Недопустимое имя файла", nil))
		return
	}
	file, err := d.attachmentFiles.UploadAttachment(ctx, id, name, part)
	if err != nil {
		var limit *http.MaxBytesError
		if errors.As(err, &limit) {
			err = status.Error(codes.ResourceExhausted, "File too large")
		}
		attachmentError(w, err)
		return
	}
	if _, err = multipart.NextPart(); !errors.Is(err, io.EOF) {
		httperrors.WriteError(w, httperrors.NewBadRequest("Допускается один файл за запрос", nil))
		return
	}
	if err = d.attachments.FinishAttachment(ctx, file); err != nil {
		attachmentError(w, err)
		return
	}
	completed = true
	httpjson.WriteJSON(w, http.StatusCreated, uploadResponse{ID: id, Attachment: file, ExpiresAt: deadline.Add(24*time.Hour - 5*time.Minute).UTC()})
}

func (d *ChatDeliveryHttpImpl) HandleReadAttachment(w http.ResponseWriter, r *http.Request) {
	user, chat, ok := attachmentActor(w, r)
	if !ok {
		return
	}
	id, err := uuid.Parse(r.PathValue("attachment_id"))
	if err != nil {
		httperrors.WriteError(w, httperrors.NewBadRequest("Invalid attachment ID", nil))
		return
	}
	file, err := d.attachments.GetVisibleAttachment(r.Context(), user, chat, id)
	if err != nil {
		attachmentError(w, err)
		return
	}
	preview := strings.HasSuffix(r.URL.Path, "/preview")
	size, contentType := file.SizeBytes, file.MIMEType
	if preview {
		size, contentType = file.PreviewSize, "image/jpeg"
		if size == 0 {
			http.NotFound(w, r)
			return
		}
	}
	fmtSize := strconv.FormatInt(size, 10)
	disposition := "inline"
	if file.Kind == "document" || r.URL.Query().Get("download") == "1" {
		disposition = "attachment"
	}
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Content-Disposition", mime.FormatMediaType(disposition, map[string]string{"filename": file.Name}))
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("Accept-Ranges", "bytes")
	offset, end, valid := attachmentRange(r.Header.Get("Range"), size)
	if !valid {
		w.Header().Set("Content-Range", "bytes */"+fmtSize)
		w.WriteHeader(http.StatusRequestedRangeNotSatisfiable)
		return
	}
	length := end - offset + 1
	w.Header().Set("Content-Length", strconv.FormatInt(length, 10))
	_ = http.NewResponseController(w).SetWriteDeadline(time.Now().Add(5 * time.Minute))
	responseStatus := http.StatusOK
	if r.Header.Get("Range") != "" {
		w.Header().Set("Content-Range", "bytes "+strconv.FormatInt(offset, 10)+"-"+strconv.FormatInt(end, 10)+"/"+fmtSize)
		responseStatus = http.StatusPartialContent
	}
	if r.Method == http.MethodHead {
		w.WriteHeader(responseStatus)
		return
	}
	sink := &attachmentBodyWriter{response: w, status: responseStatus}
	if err = d.attachmentFiles.ReadAttachment(r.Context(), file.ID, preview, offset, length, sink); err != nil {
		d.log.WarnContext(r.Context(), "ReadAttachment failed", "error", err)
		if !sink.started {
			w.Header().Del("Content-Length")
			w.Header().Del("Content-Range")
			w.Header().Del("Content-Disposition")
			if status.Code(err) == codes.NotFound {
				http.NotFound(w, r)
			} else {
				http.Error(w, "Файл временно недоступен", http.StatusBadGateway)
			}
		}
	}
}

type attachmentBodyWriter struct {
	response http.ResponseWriter
	status   int
	started  bool
}

func (w *attachmentBodyWriter) Write(data []byte) (int, error) {
	if !w.started {
		w.response.WriteHeader(w.status)
		w.started = true
	}
	return w.response.Write(data)
}

func attachmentRange(header string, size int64) (start, end int64, valid bool) {
	end = size - 1
	if header == "" {
		return 0, end, true
	}
	raw, ok := strings.CutPrefix(header, "bytes=")
	if !ok {
		return 0, 0, false
	}
	lower, upper, ok := strings.Cut(raw, "-")
	if !ok {
		return 0, 0, false
	}
	if lower == "" {
		suffix, err := strconv.ParseInt(upper, 10, 64)
		if err != nil || suffix <= 0 {
			return 0, 0, false
		}
		return max(0, size-suffix), end, true
	}
	start, err := strconv.ParseInt(lower, 10, 64)
	if err != nil || start < 0 || start >= size {
		return 0, 0, false
	}
	if upper != "" {
		requested, err := strconv.ParseInt(upper, 10, 64)
		if err != nil || requested < start {
			return 0, 0, false
		}
		end = min(end, requested)
	}
	return start, end, true
}

func (d *ChatDeliveryHttpImpl) HandleListAttachments(w http.ResponseWriter, r *http.Request) {
	user, chat, ok := attachmentActor(w, r)
	if !ok {
		return
	}
	q := r.URL.Query()
	kind := q.Get("kind")
	limit := 30
	var err error
	if q.Has("limit") {
		limit, err = strconv.Atoi(q.Get("limit"))
	}
	if err != nil || limit < 1 || limit > 50 || (kind != "file" && kind != "media" && kind != "voice") {
		httperrors.WriteError(w, httperrors.NewBadRequest("Invalid filters", nil))
		return
	}
	var cursor *uuid.UUID
	if q.Has("cursor") {
		id, err := uuid.Parse(q.Get("cursor"))
		if err != nil {
			httperrors.WriteError(w, httperrors.NewBadRequest("Invalid cursor", nil))
			return
		}
		cursor = &id
	}
	items, err := d.attachments.ListVisibleAttachments(r.Context(), user, chat, kind, cursor, limit+1)
	if err != nil {
		attachmentError(w, err)
		return
	}
	var next *uuid.UUID
	if len(items) > limit {
		items = items[:limit]
		next = &items[limit-1].ID
	}
	httpjson.WriteJSON(w, http.StatusOK, attachmentPageResponse{Items: items, NextCursor: next})
}

//easyjson:json
type uploadResponse struct {
	ID         uuid.UUID         `json:"upload_id"`
	Attachment models.Attachment `json:"attachment"`
	ExpiresAt  time.Time         `json:"expires_at"`
}

//easyjson:json
type attachmentPageResponse struct {
	Items      []models.Attachment `json:"items"`
	NextCursor *uuid.UUID          `json:"next_cursor"`
}
