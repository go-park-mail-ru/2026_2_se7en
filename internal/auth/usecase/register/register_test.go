package register

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/go-park-mail-ru/2026_2_se7en/internal/auth/models"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"
)

type mockRepo struct {
	emailExists      bool
	checkEmailErr    error
	createUserErr    error
	deleteUserCalled bool

	nickExists       bool
	checkNickErr     error
	createProfileErr error

	createSessionErr error
}

func (m *mockRepo) CheckEmailExist(ctx context.Context, email string) (bool, error) {
	return m.emailExists, m.checkEmailErr
}
func (m *mockRepo) CreateUser(ctx context.Context, email, hash string, phone *string) (*models.User, error) {
	if m.createUserErr != nil {
		return nil, m.createUserErr
	}
	return &models.User{ID: uuid.New(), Email: email, PasswordHash: hash, PhoneNumber: phone}, nil
}
func (m *mockRepo) CreateUserProfileAndSession(ctx context.Context, user *models.User, hash string, expiresAt time.Time) (*models.UserWithSession, error) {
	createdUser, err := m.CreateUser(ctx, user.Email, hash, user.PhoneNumber)
	if err != nil {
		return nil, err
	}
	createdProfile, err := m.CreateProfile(ctx, user.Profile.IconID, createdUser.ID, user.Profile.Nickname, user.Profile.FirstName, user.Profile.LastName, user.Profile.Bio)
	if err != nil {
		return nil, err
	}
	createdUser.Profile = createdProfile
	createdSession, err := m.CreateSession(ctx, createdUser.ID, expiresAt)
	if err != nil {
		return nil, err
	}
	return &models.UserWithSession{User: createdUser, SessionID: createdSession.ID}, nil
}
func (m *mockRepo) DeleteUser(ctx context.Context, userID uuid.UUID) error {
	m.deleteUserCalled = true
	return nil
}

func (m *mockRepo) FindByEmail(ctx context.Context, email string) (*models.User, error) {
	return nil, nil
}
func (m *mockRepo) FindByID(ctx context.Context, userID uuid.UUID) (*models.User, error) {
	return nil, nil
}

func (m *mockRepo) CheckNicknameExist(ctx context.Context, nickname string) (bool, error) {
	return m.nickExists, m.checkNickErr
}
func (m *mockRepo) CreateProfile(ctx context.Context, iconID *uuid.UUID, userID uuid.UUID, nickname, firstName string, lastName *string, bio *string) (*models.Profile, error) {
	if m.createProfileErr != nil {
		return nil, m.createProfileErr
	}
	return &models.Profile{ID: uuid.New(), UserID: userID, Nickname: nickname, FirstName: firstName, LastName: lastName}, nil
}

func (m *mockRepo) FindByUserID(ctx context.Context, userID uuid.UUID) (*models.Profile, error) {
	return nil, nil
}
func (m *mockRepo) FindProfile(ctx context.Context, userID uuid.UUID) (*models.Profile, error) {
	return nil, nil
}
func (m *mockRepo) UpdateProfile(ctx context.Context, userID uuid.UUID, profile models.Profile) (*models.Profile, error) {
	return nil, nil
}
func (m *mockRepo) FindPasswordHash(ctx context.Context, userID uuid.UUID) (string, error) {
	return "", nil
}
func (m *mockRepo) UpdatePassword(ctx context.Context, userID uuid.UUID, oldHash, newHash string) (bool, error) {
	return false, nil
}
func (m *mockRepo) UpdatePhone(ctx context.Context, userID uuid.UUID, phone *string) error {
	return nil
}

func (m *mockRepo) CreateSession(ctx context.Context, userID uuid.UUID, expiresAt time.Time) (*models.Session, error) {
	if m.createSessionErr != nil {
		return nil, m.createSessionErr
	}
	return &models.Session{ID: uuid.New(), UserID: userID, ExpiresAt: expiresAt}, nil
}

func (m *mockRepo) DeleteSession(ctx context.Context, sessionID uuid.UUID) error { return nil }
func (m *mockRepo) GetSessionUser(ctx context.Context, sessionID uuid.UUID) (*models.SessionUser, error) {
	return &models.SessionUser{}, nil
}
func (m *mockRepo) ExtendSession(ctx context.Context, sessionID uuid.UUID, expiresAt time.Time) error {
	return nil
}

type memoryPending struct {
	mu sync.Mutex
	p  *models.PendingRegistration
}

func (m *memoryPending) Mutate(ctx context.Context, email string, id uuid.UUID, fn func(context.Context, *models.PendingRegistration) (*models.PendingRegistration, error)) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	var p *models.PendingRegistration
	if m.p != nil && (email == m.p.User.Email || (email == "" && id == m.p.ID)) {
		data, _ := json.Marshal(m.p)
		_ = json.Unmarshal(data, &p)
	}
	next, err := fn(ctx, p)
	if err == nil {
		m.p = next
	}
	return err
}

type captureMail struct {
	code  string
	count int
	err   error
}

func (m *captureMail) SendCode(_ context.Context, _ string, code string) error {
	if m.err != nil {
		return m.err
	}
	m.code = code
	m.count++
	return nil
}
func setup() (*RegisterUsecaseImpl, *mockRepo, *memoryPending, *captureMail, *models.User) {
	repo := &mockRepo{}
	pending := &memoryPending{}
	mail := &captureMail{}
	uc := NewRegisterUsecase(repo, repo, pending, mail)
	now := time.Date(2026, 12, 14, 12, 0, 0, 0, time.UTC)
	uc.now = func() time.Time { return now }
	return uc, repo, pending, mail, &models.User{Email: " Test@Example.com ", Profile: &models.Profile{Nickname: "testnick", FirstName: "Test"}}
}
func TestRegistrationOnlyCreatesAccountAfterVerification(t *testing.T) {
	uc, repo, pending, mail, user := setup()
	ctx := context.Background()
	repo.createUserErr = errors.New("must not create before confirmation")
	challenge, err := uc.Begin(ctx, user, "password123")
	if err != nil {
		t.Fatal(err)
	}
	if challenge.Email != "test@example.com" || challenge.RegistrationID == uuid.Nil || len(mail.code) != 6 {
		t.Fatalf("bad challenge: %+v", challenge)
	}
	if !challenge.ExpiresAt.Equal(uc.now().Add(10*time.Minute)) || !challenge.ResendAt.Equal(uc.now().Add(5*time.Minute)) {
		t.Fatal("incorrect deadlines")
	}
	if bcrypt.CompareHashAndPassword([]byte(pending.p.PasswordHash), []byte("password123")) != nil {
		t.Fatal("password not hashed")
	}
	if pending.p.CodeHash == mail.code {
		t.Fatal("plaintext code stored")
	}
	repo.createUserErr = nil
	result, err := uc.Verify(ctx, challenge.RegistrationID, mail.code)
	if err != nil {
		t.Fatal(err)
	}
	if result.SessionID == uuid.Nil || result.User.Email != challenge.Email || pending.p != nil {
		t.Fatal("verification did not consume challenge")
	}
	if _, err = uc.Verify(ctx, challenge.RegistrationID, mail.code); !errors.Is(err, models.ErrRegistrationNotFound) {
		t.Fatalf("reused code: %v", err)
	}
}
func TestRegistrationAttemptLimitAndResend(t *testing.T) {
	uc, _, pending, mail, user := setup()
	ctx := context.Background()
	challenge, err := uc.Begin(ctx, user, "password123")
	if err != nil {
		t.Fatal(err)
	}
	wrong := "000000"
	if wrong == mail.code {
		wrong = "000001"
	}
	for i := 1; i <= 5; i++ {
		_, err = uc.Verify(ctx, challenge.RegistrationID, wrong)
		want := models.ErrCodeInvalid
		if i == 5 {
			want = models.ErrCodeAttempts
		}
		if !errors.Is(err, want) || pending.p.Attempts != i {
			t.Fatalf("attempt %d: %v", i, err)
		}
		var codeError *models.RegistrationCodeError
		if !errors.As(err, &codeError) || codeError.Remaining != models.RegistrationMaxAttempts-i {
			t.Fatalf("attempt %d did not return the remaining attempts: %v", i, err)
		}
	}
	if _, err = uc.Verify(ctx, challenge.RegistrationID, mail.code); !errors.Is(err, models.ErrCodeAttempts) {
		t.Fatal("correct code bypassed exhausted attempts")
	}
	if _, err = uc.Resend(ctx, challenge.RegistrationID); !errors.Is(err, models.ErrResendTooSoon) {
		t.Fatal("early resend allowed")
	}
	if _, err = uc.Begin(ctx, user, "changedpassword"); !errors.Is(err, models.ErrResendTooSoon) {
		t.Fatal("repeat registration bypassed resend interval")
	}
	next := uc.now().Add(5 * time.Minute)
	uc.now = func() time.Time { return next }
	resent, err := uc.Resend(ctx, challenge.RegistrationID)
	if err != nil {
		t.Fatal(err)
	}
	if mail.count != 2 || pending.p.Attempts != 0 || !resent.ExpiresAt.Equal(next.Add(10*time.Minute)) {
		t.Fatal("resend did not reset code state")
	}
	if _, err = uc.Verify(ctx, resent.RegistrationID, mail.code); err != nil {
		t.Fatal(err)
	}
}
func TestRegistrationExpiryAndSMTPFailure(t *testing.T) {
	uc, _, pending, mail, user := setup()
	ctx := context.Background()
	mail.err = errors.New("smtp failed")
	if _, err := uc.Begin(ctx, user, "password123"); !errors.Is(err, models.ErrMailUnavailable) || pending.p != nil {
		t.Fatal("failed send saved challenge")
	}
	mail.err = nil
	challenge, err := uc.Begin(ctx, user, "password123")
	if err != nil {
		t.Fatal(err)
	}
	oldCode := mail.code
	oldHash := pending.p.CodeHash
	next := uc.now().Add(5 * time.Minute)
	uc.now = func() time.Time { return next }
	mail.err = errors.New("smtp failed")
	if _, err = uc.Resend(ctx, challenge.RegistrationID); !errors.Is(err, models.ErrMailUnavailable) || pending.p.CodeHash != oldHash {
		t.Fatal("failed resend invalidated old code")
	}
	next = challenge.ExpiresAt
	if _, err = uc.Verify(ctx, challenge.RegistrationID, oldCode); !errors.Is(err, models.ErrCodeExpired) {
		t.Fatalf("expiry: %v", err)
	}
}
func TestRegistrationConflictsAndTransactionFailure(t *testing.T) {
	for _, tc := range []struct {
		name      string
		configure func(*mockRepo)
		want      error
	}{
		{"email", func(r *mockRepo) { r.emailExists = true }, models.ErrEmailTaken},
		{"nickname", func(r *mockRepo) { r.nickExists = true }, models.ErrNicknameTaken},
		{"lookup", func(r *mockRepo) { r.checkEmailErr = models.ErrUserNotFound }, models.ErrUserNotFound},
	} {
		t.Run(tc.name, func(t *testing.T) {
			uc, repo, pending, mail, user := setup()
			tc.configure(repo)
			if _, err := uc.Begin(context.Background(), user, "password123"); !errors.Is(err, tc.want) || pending.p != nil || mail.count != 0 {
				t.Fatalf("unexpected result %v", err)
			}
		})
	}
	uc, repo, pending, mail, user := setup()
	ctx := context.Background()
	challenge, err := uc.Begin(ctx, user, "password123")
	if err != nil {
		t.Fatal(err)
	}
	repo.createSessionErr = errors.New("session failure")
	if _, err = uc.Verify(ctx, challenge.RegistrationID, mail.code); err == nil || pending.p == nil {
		t.Fatal("failed transaction consumed code")
	}
	repo.createSessionErr = nil
	if _, err = uc.Verify(ctx, challenge.RegistrationID, mail.code); err != nil {
		t.Fatal(err)
	}
}
func TestConcurrentVerificationConsumesOnce(t *testing.T) {
	uc, _, _, mail, user := setup()
	ctx := context.Background()
	challenge, err := uc.Begin(ctx, user, "password123")
	if err != nil {
		t.Fatal(err)
	}
	results := make(chan error, 2)
	for i := 0; i < 2; i++ {
		go func() { _, err := uc.Verify(ctx, challenge.RegistrationID, mail.code); results <- err }()
	}
	first, second := <-results, <-results
	firstWon := first == nil && errors.Is(second, models.ErrRegistrationNotFound)
	secondWon := second == nil && errors.Is(first, models.ErrRegistrationNotFound)
	if !firstWon && !secondWon {
		t.Fatalf("results: %v, %v", first, second)
	}
}
func TestRestartReplacesChallengeAndInvalidatesPreviousID(t *testing.T) {
	uc, _, _, mail, user := setup()
	ctx := context.Background()
	old, err := uc.Begin(ctx, user, "password123")
	if err != nil {
		t.Fatal(err)
	}
	oldCode := mail.code
	next := uc.now().Add(5 * time.Minute)
	uc.now = func() time.Time { return next }
	fresh, err := uc.Begin(ctx, user, "newpassword123")
	if err != nil {
		t.Fatal(err)
	}
	if fresh.RegistrationID == old.RegistrationID {
		t.Fatal("challenge ID not rotated")
	}
	if _, err = uc.Verify(ctx, old.RegistrationID, oldCode); !errors.Is(err, models.ErrRegistrationNotFound) {
		t.Fatal("old challenge accepted")
	}
	if _, err = uc.Verify(ctx, fresh.RegistrationID, mail.code); err != nil {
		t.Fatal(err)
	}
}
