package avatar

import (
	"bytes"
	"mime/multipart"
	"net/http/httptest"
	"net/textproto"
	"strings"
	"testing"
)

func TestExtractAvatar(t *testing.T) {
	validRequest := func(t *testing.T, name, contentType string, content []byte) {
		var body bytes.Buffer
		writer := multipart.NewWriter(&body)
		header := make(textproto.MIMEHeader)
		header.Set("Content-Disposition", `form-data; name="file"; filename="`+name+`"`)
		header.Set("Content-Type", contentType)
		part, err := writer.CreatePart(header)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := part.Write(content); err != nil {
			t.Fatal(err)
		}
		if err := writer.Close(); err != nil {
			t.Fatal(err)
		}
		req := httptest.NewRequest("POST", "/avatar", &body)
		req.Header.Set("Content-Type", writer.FormDataContentType())
		response := httptest.NewRecorder()
		upload, cleanup, err := Extract(response, req)
		if err != nil {
			t.Fatalf("Extract() error = %v", err)
		}
		if upload == nil || upload.Filename != name || upload.Size != int64(len(content)) {
			t.Fatalf("unexpected extracted upload: %#v", upload)
		}
		if cleanup != nil {
			cleanup()
		}
	}
	validRequest(t, "avatar.png", "image/png", []byte("\x89PNG\r\n\x1a\ncontent"))

	var badBody bytes.Buffer
	writer := multipart.NewWriter(&badBody)
	part, err := writer.CreateFormFile("file", "text.txt")
	if err != nil {
		t.Fatal(err)
	}
	_, _ = part.Write([]byte("plain text"))
	_ = writer.Close()
	badReq := httptest.NewRequest("POST", "/avatar", &badBody)
	badReq.Header.Set("Content-Type", writer.FormDataContentType())
	if _, cleanup, err := Extract(httptest.NewRecorder(), badReq); err == nil {
		t.Fatal("non-image upload accepted")
	} else if cleanup != nil {
		cleanup()
	}

	missing := httptest.NewRequest("POST", "/avatar", strings.NewReader("not multipart"))
	if _, _, err := Extract(httptest.NewRecorder(), missing); err == nil {
		t.Fatal("invalid multipart body accepted")
	}
}
