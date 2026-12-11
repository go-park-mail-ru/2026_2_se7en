package validation

import (
	"strings"
	"testing"

	"github.com/go-park-mail-ru/2026_2_se7en/internal/infrastructure/http/httperrors"
)

func TestValidators(t *testing.T) {
	longEmail := strings.Repeat("a", MaxEmailLen+1)
	longPassword := strings.Repeat("a", MaxPasswordLen+1)
	longNickname := strings.Repeat("a", MaxNicknameLen+1)
	longFirst := strings.Repeat("a", MaxFirstNameLen+1)
	longLast := strings.Repeat("a", MaxLastNameLen+1)
	longPseudonym := strings.Repeat("a", MaxPseudonymLen+1)
	phone := "+79991234567"
	badPhone := "abc"
	last := "Иванов"
	shortLast := "Я"
	text := "hello"

	cases := []struct {
		name      string
		got       *httperrors.ErrorDetail
		wantValid bool
	}{
		{"email valid", ValidateEmail("a@example.org"), true}, {"email required", ValidateEmail(""), false}, {"email too long", ValidateEmail(longEmail), false}, {"email invalid", ValidateEmail("not-an-email"), false},
		{"password valid", ValidatePassword("12345678"), true}, {"password required", ValidatePassword(""), false}, {"password length", ValidatePassword(longPassword), false},
		{"phone nil", ValidatePhoneNumber(nil), true}, {"phone valid", ValidatePhoneNumber(&phone), true}, {"phone invalid", ValidatePhoneNumber(&badPhone), false},
		{"nickname valid", ValidateNickname("user_123"), true}, {"nickname required", ValidateNickname(""), false}, {"nickname length", ValidateNickname("ab"), false}, {"nickname format", ValidateNickname("bad-name"), false}, {"nickname too long", ValidateNickname(longNickname), false},
		{"first name valid", ValidateFirstName(" Мария "), true}, {"first name required", ValidateFirstName(" "), false}, {"first name length", ValidateFirstName("Я"), false}, {"first name digits", ValidateFirstName("Иван2"), false}, {"first name too long", ValidateFirstName(longFirst), false},
		{"last name nil", ValidateLastName(nil), true}, {"last name blank", ValidateLastName(ptr("  ")), true}, {"last name valid", ValidateLastName(&last), true}, {"last name short", ValidateLastName(&shortLast), false}, {"last name long", ValidateLastName(&longLast), false},
		{"pseudonym valid", ValidatePseudonym(&text), true}, {"pseudonym too long", ValidatePseudonym(&longPseudonym), false}, {"pseudonym nil", ValidatePseudonym(nil), true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if gotValid := tc.got == nil; gotValid != tc.wantValid {
				t.Fatalf("got valid=%t, want %t (detail: %#v)", gotValid, tc.wantValid, tc.got)
			}
		})
	}
}

func ptr(s string) *string { return &s }

func TestPhoneNumberBoundaries(t *testing.T) {
	for _, phone := range []string{"0123456789", "+0123456789", "123456789012345", "+123456789012345"} {
		t.Run(phone, func(t *testing.T) {
			if detail := ValidatePhoneNumber(&phone); detail != nil {
				t.Fatal(detail)
			}
		})
	}
	for _, phone := range []string{"+12", "123456789", "+123456789", "1234567890123456", "+1234567890123456", "+12345x7890", "+１２３４５６７８９０"} {
		t.Run(phone, func(t *testing.T) {
			detail := ValidatePhoneNumber(&phone)
			if detail == nil || detail.Field != "phone_number" {
				t.Fatalf("got %#v", detail)
			}
		})
	}
}
