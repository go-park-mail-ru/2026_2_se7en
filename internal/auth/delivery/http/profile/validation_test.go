package profile

import (
	"strings"
	"testing"
)

func TestUpdateProfileRequestValidationAndNormalization(t *testing.T) {
	email, phone, first, last := "  TEST@example.com ", "  +79991234567  ", " Alice ", " Smith "
	req := &UpdateProfileRequest{Email: &email, PhoneNumber: &phone, FirstName: &first, LastName: &last}
	if details := req.IsValid(); len(details) != 0 {
		t.Fatalf("details = %+v", details)
	}
	if *req.Email != "test@example.com" || *req.PhoneNumber != "+79991234567" {
		t.Fatalf("request not normalized: %+v", req)
	}
}

func TestUpdateProfileRequestReturnsFieldErrors(t *testing.T) {
	email, nickname, first, phone := "bad", "!", "", "letters"
	req := &UpdateProfileRequest{Email: &email, Nickname: &nickname, FirstName: &first, PhoneNumber: &phone}
	if details := req.IsValid(); len(details) < 4 {
		t.Fatalf("details = %+v, want validation errors", details)
	}
}

func TestUpdateProfileBioLimit(t *testing.T) {
	bio := strings.Repeat("я", 1000)
	if details := (&UpdateProfileRequest{Bio: &bio}).IsValid(); len(details) != 0 {
		t.Fatal(details)
	}
	bio += "я"
	if details := (&UpdateProfileRequest{Bio: &bio}).IsValid(); len(details) != 1 || details[0].Field != "bio" {
		t.Fatal(details)
	}
}
