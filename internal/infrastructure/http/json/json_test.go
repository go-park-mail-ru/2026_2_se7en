package httpjson_test

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-park-mail-ru/2026_2_se7en/internal/auth/delivery/http/auth"
	"github.com/go-park-mail-ru/2026_2_se7en/internal/infrastructure/http/httperrors"
	httpjson "github.com/go-park-mail-ru/2026_2_se7en/internal/infrastructure/http/json"
	"github.com/mailru/easyjson/jwriter"
)

func TestJSONDecoderResponses(t *testing.T) {
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	handler := httpjson.NewJSONDecoder(func(_ http.ResponseWriter, _ *http.Request, req *auth.LoginRequest) *httperrors.HTTPError {
		if req.Email == "conflict@example.org" {
			return httperrors.NewConflict("duplicate", nil)
		}
		return nil
	}, log)
	cases := []struct {
		name, body string
		want       int
		message    string
	}{
		{"success", `{"email":"test@example.org","password":"password123"}`, 200, ""},
		{"invalid JSON", `{`, 400, "Invalid JSON format"},
		{"validation", `{}`, 400, "Validation failed"},
		{"handler error", `{"email":"conflict@example.org","password":"password123"}`, 409, "duplicate"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest("POST", "/", strings.NewReader(tc.body))
			response := httptest.NewRecorder()
			handler.ServeHTTP(response, req)
			if response.Code != tc.want {
				t.Fatalf("status = %d, want %d", response.Code, tc.want)
			}
			if tc.message != "" {
				var body httperrors.ErrorResponse
				if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil || body.Message != tc.message {
					t.Fatalf("unexpected error body: %s (%v)", response.Body.String(), err)
				}
			}
		})
	}
	req := httptest.NewRequest("POST", "/", strings.NewReader(""))
	req.Body = nil
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, req)
	if response.Code != 400 {
		t.Fatalf("nil body status = %d", response.Code)
	}
}

type failingResponse struct{}

func (failingResponse) MarshalEasyJSON(w *jwriter.Writer) {
	w.Error = errors.New("private encoding detail")
}

func TestWriteJSON_EncodingError(t *testing.T) {
	rec := httptest.NewRecorder()
	httpjson.WriteJSON(rec, http.StatusOK, failingResponse{})
	if rec.Code != http.StatusInternalServerError || rec.Result().Header.Get("Content-Type") != "application/json" {
		t.Fatalf("unexpected status/headers: %d %v", rec.Code, rec.Result().Header)
	}
	var body struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("invalid error JSON: %v", err)
	}
	if body.Code != "INTERNAL_ERROR" || body.Message != "JSON encoding failed" || strings.Contains(rec.Body.String(), "private encoding detail") {
		t.Fatalf("unexpected error body: %s", rec.Body.String())
	}
}
