package csrf

import (
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestHashTokenValidation(t *testing.T) {
	tokenizer, err := NewHMACHashToken("test-secret-with-at-least-32-bytes")
	if err != nil {
		t.Fatal(err)
	}
	sessionID, userID := uuid.New(), uuid.New()
	expires := time.Now().Add(time.Hour).Unix()
	token := tokenizer.Create(sessionID, userID, expires)

	if err := tokenizer.Check(sessionID, userID, token); err != nil {
		t.Fatalf("valid token rejected: %v", err)
	}
	if err := tokenizer.Check(sessionID, userID, tokenizer.Create(sessionID, userID, time.Now().Add(-time.Hour).Unix())); err == nil {
		t.Fatal("expired token accepted")
	}
	if err := tokenizer.Check(sessionID, userID, "broken"); err == nil {
		t.Fatal("malformed token accepted")
	}
	if err := tokenizer.Check(sessionID, uuid.New(), token); err == nil {
		t.Fatal("token for another user accepted")
	}
	if _, err := NewHMACHashToken("short"); err == nil {
		t.Fatal("short secret accepted")
	}
}
