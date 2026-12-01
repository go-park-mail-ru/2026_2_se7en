package metrics

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/go-park-mail-ru/2026_2_se7en/internal/infrastructure/http/middleware"
	"github.com/gorilla/websocket"
	"github.com/prometheus/client_golang/prometheus"
)

func TestHTTPMiddlewareRecordsWebSocketUpgrade(t *testing.T) {
	m := New("messenger")
	t.Cleanup(func() {
		prometheus.Unregister(m.httpRequestsTotal)
		prometheus.Unregister(m.httpDuration)
		prometheus.Unregister(m.grpcRequestsTotal)
		prometheus.Unregister(m.grpcDuration)
	})
	mux := http.NewServeMux()
	mux.HandleFunc("GET /ws", func(w http.ResponseWriter, r *http.Request) {
		upgrader := websocket.Upgrader{}
		conn, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			t.Errorf("upgrade: %v", err)
			return
		}
		defer conn.Close()
		if err := conn.WriteMessage(websocket.TextMessage, []byte("connected")); err != nil {
			t.Errorf("write WebSocket message: %v", err)
		}
	})
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	handler := middleware.RequestIDMiddleware(middleware.AccessLogMiddleware(m.HTTPMiddleware(mux), log))
	done := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer close(done)
		handler.ServeHTTP(w, r)
	}))
	defer server.Close()

	dialer := websocket.Dialer{HandshakeTimeout: 5 * time.Second}
	conn, response, err := dialer.DialContext(t.Context(), "ws"+strings.TrimPrefix(server.URL, "http")+"/ws", nil)
	if err != nil {
		if response != nil {
			defer response.Body.Close()
			t.Fatalf("WebSocket handshake returned HTTP %d: %v", response.StatusCode, err)
		}
		t.Fatal(err)
	}
	defer conn.Close()
	if response.StatusCode != http.StatusSwitchingProtocols {
		t.Fatalf("handshake status = %d, want 101", response.StatusCode)
	}
	if err := conn.SetReadDeadline(time.Now().Add(5 * time.Second)); err != nil {
		t.Fatal(err)
	}
	_, data, err := conn.ReadMessage()
	if err != nil || string(data) != "connected" {
		t.Fatalf("WebSocket message = %q, error = %v", data, err)
	}
	<-done

	recorder := httptest.NewRecorder()
	m.Handler().ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/metrics", nil))
	want := `http_requests_total{method="GET",path="GET /ws",service="messenger",status="Switching Protocols"} 1`
	if !strings.Contains(recorder.Body.String(), want+"\n") {
		t.Errorf("expected /metrics to include %s", want)
	}
}
