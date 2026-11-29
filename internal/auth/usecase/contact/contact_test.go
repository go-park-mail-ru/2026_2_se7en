package contact

import (
	"context"
	"errors"
	"log/slog"
	"testing"

	"github.com/go-park-mail-ru/2026_2_se7en/internal/auth/models"
	"github.com/google/uuid"
	"go.uber.org/mock/gomock"
)

type testOnlineStatusClient map[uuid.UUID]bool

func (c testOnlineStatusClient) GetOnlineStatus(_ context.Context, userIDs []uuid.UUID) (map[uuid.UUID]bool, error) {
	statuses := make(map[uuid.UUID]bool, len(userIDs))
	for _, userID := range userIDs {
		statuses[userID] = c[userID]
	}
	return statuses, nil
}

func TestContactUsecase_CreateContact_Success(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	mockContactRepo := NewMockContactRepository(ctrl)
	mockUserRepo := NewMockUserRepository(ctrl)
	uc := NewContactUsecase(mockContactRepo, mockUserRepo, nil, nil, slog.Default())

	userID := uuid.New()
	targetUserID := uuid.New()
	nickname := "testnick"
	var pseudonym *string

	mockUserRepo.EXPECT().
		FindByNickname(gomock.Any(), nickname).
		Return(&models.Profile{UserID: targetUserID, Nickname: nickname}, nil)

	mockContactRepo.EXPECT().
		CreateContact(gomock.Any(), userID, targetUserID, pseudonym).
		Return(nil)

	err := uc.CreateContact(context.Background(), userID, nickname, pseudonym)
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
}

func TestContactUsecase_CreateContact_SelfAdd(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	mockContactRepo := NewMockContactRepository(ctrl)
	mockUserRepo := NewMockUserRepository(ctrl)
	uc := NewContactUsecase(mockContactRepo, mockUserRepo, nil, nil, slog.Default())

	userID := uuid.New()

	mockUserRepo.EXPECT().
		FindByNickname(gomock.Any(), "mynick").
		Return(&models.Profile{UserID: userID, Nickname: "mynick"}, nil)

	err := uc.CreateContact(context.Background(), userID, "mynick", nil)
	if !errors.Is(err, models.ErrCannotAddSelfAsContact) {
		t.Errorf("expected ErrCannotAddSelfAsContact, got %v", err)
	}
}

func TestContactUsecase_CreateContact_AlreadyExists(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	mockContactRepo := NewMockContactRepository(ctrl)
	mockUserRepo := NewMockUserRepository(ctrl)
	uc := NewContactUsecase(mockContactRepo, mockUserRepo, nil, nil, slog.Default())

	userID := uuid.New()
	targetUserID := uuid.New()

	mockUserRepo.EXPECT().
		FindByNickname(gomock.Any(), "existing").
		Return(&models.Profile{UserID: targetUserID, Nickname: "existing"}, nil)

	mockContactRepo.EXPECT().
		CreateContact(gomock.Any(), userID, targetUserID, gomock.Any()).
		Return(models.ErrContactAlreadyExists)

	err := uc.CreateContact(context.Background(), userID, "existing", nil)
	if !errors.Is(err, models.ErrContactAlreadyExists) {
		t.Errorf("expected ErrContactAlreadyExists, got %v", err)
	}
}

func TestContactUsecase_GetContactsList_Success(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	userID := uuid.New()
	contactUserID := uuid.New()
	mockContactRepo := NewMockContactRepository(ctrl)
	mockUserRepo := NewMockUserRepository(ctrl)
	uc := NewContactUsecase(mockContactRepo, mockUserRepo, nil, testOnlineStatusClient{contactUserID: true}, slog.Default())
	expectedContacts := []models.Contact{
		{
			UserID:        userID,
			ContactUserID: contactUserID,
			Profile:       &models.Profile{Nickname: "friend", FirstName: "John"},
			IsOnline:      true,
		},
	}

	mockContactRepo.EXPECT().
		GetContactsList(gomock.Any(), userID, 20, 0, "").
		Return(expectedContacts, nil)

	contacts, err := uc.GetContactsList(context.Background(), userID, 20, 0, "")
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if len(contacts) != 1 || contacts[0].Profile.Nickname != "friend" {
		t.Errorf("unexpected contacts list: %+v", contacts)
	}
}

func TestContactUsecase_CreateContact_PropagatesLookupErrors(t *testing.T) {
	for _, tc := range []struct {
		name string
		err  error
	}{
		{name: "user missing", err: models.ErrUserNotFound},
		{name: "repository failure", err: errors.New("lookup failed")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctrl := gomock.NewController(t)
			userRepo := NewMockUserRepository(ctrl)
			contactRepo := NewMockContactRepository(ctrl)
			userRepo.EXPECT().FindByNickname(gomock.Any(), "absent").Return(nil, tc.err)
			err := NewContactUsecase(contactRepo, userRepo, nil, nil, slog.Default()).CreateContact(context.Background(), uuid.New(), "absent", nil)
			if !errors.Is(err, tc.err) {
				t.Fatalf("err = %v, want %v", err, tc.err)
			}
		})
	}
}

func TestContactUsecase_DeleteContact(t *testing.T) {
	for _, tc := range []struct {
		name             string
		repoErr, wantErr error
	}{
		{name: "success"},
		{name: "not found", repoErr: models.ErrContactNotFound, wantErr: models.ErrContactNotFound},
		{name: "database error", repoErr: errors.New("delete failed"), wantErr: errors.New("delete failed")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctrl := gomock.NewController(t)
			repo := NewMockContactRepository(ctrl)
			userID, contactID := uuid.New(), uuid.New()
			repo.EXPECT().DeleteContact(gomock.Any(), userID, contactID).Return(tc.repoErr)
			err := NewContactUsecase(repo, NewMockUserRepository(ctrl), nil, nil, slog.Default()).DeleteContact(context.Background(), userID, contactID)
			if tc.wantErr == nil && err != nil {
				t.Fatalf("err = %v", err)
			}
			if tc.wantErr != nil && (err == nil || err.Error() != tc.wantErr.Error()) {
				t.Fatalf("err = %v, want %v", err, tc.wantErr)
			}
		})
	}
}
