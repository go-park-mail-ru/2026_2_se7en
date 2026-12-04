package profile

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log/slog"
	"testing"

	"github.com/go-park-mail-ru/2026_2_se7en/internal/auth/models"
	"github.com/google/uuid"
)

type testTxManager struct{ err error }

func (m *testTxManager) WithinTransaction(ctx context.Context, fn func(context.Context) error) error {
	if m.err != nil {
		return m.err
	}
	return fn(ctx)
}

type testUserRepository struct {
	user                           *models.User
	err                            error
	updateEmailErr, updatePhoneErr error
	updatedEmail                   string
	updatedPhone                   *string
}

func (r *testUserRepository) FindByID(context.Context, uuid.UUID) (*models.User, error) {
	return r.user, r.err
}
func (r *testUserRepository) UpdateEmail(_ context.Context, _ uuid.UUID, email string) error {
	r.updatedEmail = email
	return r.updateEmailErr
}
func (r *testUserRepository) UpdatePhone(_ context.Context, _ uuid.UUID, phone *string) error {
	r.updatedPhone = phone
	return r.updatePhoneErr
}

type testProfileRepository struct {
	profile                           *models.Profile
	err                               error
	updateErr, updateIconErr          error
	updatedID                         uuid.UUID
	updatedNickname, updatedFirstName string
	updatedLastName, updatedBio       *string
	iconID                            uuid.UUID
}

func (r *testProfileRepository) FindByUserID(context.Context, uuid.UUID) (*models.Profile, error) {
	return r.profile, r.err
}
func (r *testProfileRepository) Update(_ context.Context, id uuid.UUID, nickname, firstName string, lastName, bio *string) error {
	r.updatedID, r.updatedNickname, r.updatedFirstName, r.updatedLastName, r.updatedBio = id, nickname, firstName, lastName, bio
	return r.updateErr
}
func (r *testProfileRepository) UpdateIcon(_ context.Context, _ uuid.UUID, fileID uuid.UUID) error {
	r.iconID = fileID
	return r.updateIconErr
}

type testFileClient struct {
	file        *models.File
	files       map[uuid.UUID]*models.File
	uploadErr   error
	getFilesErr error
	deleteErr   error
	uploads     []*models.FileUpload
	deletedIDs  []uuid.UUID
}

func (c *testFileClient) UploadAvatar(_ context.Context, upload *models.FileUpload) (*models.File, error) {
	c.uploads = append(c.uploads, upload)
	return c.file, c.uploadErr
}

func (c *testFileClient) GetAvatarContent(context.Context, uuid.UUID) (*models.AvatarContent, error) {
	return nil, nil
}

func (c *testFileClient) GetFiles(_ context.Context, ids []uuid.UUID) (map[uuid.UUID]*models.File, error) {
	if c.getFilesErr != nil {
		return nil, c.getFilesErr
	}
	files := make(map[uuid.UUID]*models.File, len(ids))
	for _, id := range ids {
		if file := c.files[id]; file != nil {
			files[id] = file
		}
	}
	return files, nil
}

func (c *testFileClient) DeleteFile(_ context.Context, id uuid.UUID) error {
	c.deletedIDs = append(c.deletedIDs, id)
	return c.deleteErr
}

func newTestUsecase(ur *testUserRepository, pr *testProfileRepository, fileClient *testFileClient) *ProfileUsecaseImpl {
	return NewProfileUsecase(&testTxManager{}, ur, pr, fileClient, slog.New(slog.NewTextHandler(io.Discard, nil)))
}

func TestGetAndUpdateProfile(t *testing.T) {
	ctx := context.Background()
	userID, profileID := uuid.New(), uuid.New()
	baseUser := &models.User{ID: userID, Email: "old@example.org"}
	baseProfile := &models.Profile{ID: profileID, Nickname: "old", FirstName: "Имя", LastName: ptr("Фамилия"), Bio: ptr("bio")}

	ur, pr := &testUserRepository{user: baseUser}, &testProfileRepository{profile: baseProfile}
	uc := newTestUsecase(ur, pr, &testFileClient{})
	user, prof, err := uc.GetProfile(ctx, userID)
	if err != nil || user != baseUser || prof != baseProfile {
		t.Fatalf("GetProfile() = %#v, %#v, %v", user, prof, err)
	}

	ur.user = nil
	if _, _, err := uc.GetProfile(ctx, userID); !errors.Is(err, models.ErrUserNotFound) {
		t.Fatalf("missing user error = %v", err)
	}
	ur.user, ur.err = baseUser, errors.New("read user")
	if _, _, err := uc.GetProfile(ctx, userID); !errors.Is(err, ur.err) {
		t.Fatalf("user repository error = %v", err)
	}
	ur.err = nil
	pr.err = errors.New("read profile")
	if _, _, err := uc.GetProfile(ctx, userID); !errors.Is(err, pr.err) {
		t.Fatalf("profile repository error = %v", err)
	}
	pr.err = nil

	email, phone, nickname, firstName, emptyLast, bio := "new@example.org", "+79990000000", "newnick", "Новое имя", "  ", "new bio"
	err = uc.UpdateProfile(ctx, userID, UpdateParams{Email: &email, PhoneNumber: &phone, Nickname: &nickname, FirstName: &firstName, LastName: &emptyLast, Bio: &bio})
	if err != nil {
		t.Fatalf("UpdateProfile() = %v", err)
	}
	if ur.updatedEmail != email || ur.updatedPhone == nil || *ur.updatedPhone != phone || pr.updatedNickname != nickname || pr.updatedFirstName != firstName || pr.updatedLastName != nil || pr.updatedBio != &bio {
		t.Fatalf("profile update fields: user=%#v profile=%#v", ur, pr)
	}

	pr.profile = nil
	if err := uc.UpdateProfile(ctx, userID, UpdateParams{}); !errors.Is(err, models.ErrProfileNotFound) {
		t.Fatalf("missing profile update error = %v", err)
	}
	pr.profile = baseProfile
	ur.user = nil
	if err := uc.UpdateProfile(ctx, userID, UpdateParams{}); !errors.Is(err, models.ErrUserNotFound) {
		t.Fatalf("missing user update error = %v", err)
	}
	ur.user = baseUser
	pr.err = errors.New("profile lookup failed")
	if err := uc.UpdateProfile(ctx, userID, UpdateParams{}); !errors.Is(err, pr.err) {
		t.Fatalf("profile lookup error = %v", err)
	}
	pr.err = nil
	ur.updateEmailErr = errors.New("email update failed")
	if err := uc.UpdateProfile(ctx, userID, UpdateParams{Email: &email}); !errors.Is(err, ur.updateEmailErr) {
		t.Fatalf("email update error = %v", err)
	}
	ur.updateEmailErr = nil
	ur.updatePhoneErr = errors.New("phone update failed")
	if err := uc.UpdateProfile(ctx, userID, UpdateParams{PhoneNumber: &phone}); !errors.Is(err, ur.updatePhoneErr) {
		t.Fatalf("phone update error = %v", err)
	}
	ur.updatePhoneErr = nil
	pr.updateErr = errors.New("profile update failed")
	if err := uc.UpdateProfile(ctx, userID, UpdateParams{}); !errors.Is(err, pr.updateErr) {
		t.Fatalf("profile update error = %v", err)
	}
}

func TestUploadAvatar(t *testing.T) {
	t.Chdir(t.TempDir())
	ctx := context.Background()
	userID, profileID, fileID := uuid.New(), uuid.New(), uuid.New()
	userModel := &models.User{ID: userID}
	profileModel := &models.Profile{ID: profileID}
	fileModel := &models.File{ID: fileID, URL: "/uploads/avatar.png"}
	ur := &testUserRepository{user: userModel}
	pr := &testProfileRepository{profile: profileModel}
	fileClient := &testFileClient{file: fileModel}
	uc := newTestUsecase(ur, pr, fileClient)

	file := &models.FileUpload{Reader: bytes.NewReader([]byte("image")), Filename: "avatar.png", Size: 5, ContentType: "image/png"}
	gotFile, err := uc.UploadAvatar(ctx, userID, file)
	if err != nil || gotFile != fileModel || pr.iconID != fileID {
		t.Fatalf("UploadAvatar() = %#v, %v", gotFile, err)
	}

	pr.profile = nil
	if _, err := uc.UploadAvatar(ctx, userID, &models.FileUpload{Reader: bytes.NewReader([]byte("x")), Size: 1, ContentType: "image/png"}); !errors.Is(err, models.ErrProfileNotFound) {
		t.Fatalf("missing profile avatar error = %v", err)
	}
	pr.profile = profileModel
	fileClient.uploadErr = errors.New("file service failed")
	if _, err := uc.UploadAvatar(ctx, userID, &models.FileUpload{Reader: bytes.NewReader([]byte("x")), Size: 1, ContentType: "image/png"}); !errors.Is(err, fileClient.uploadErr) {
		t.Fatalf("file upload error = %v", err)
	}
	fileClient.uploadErr = nil
	pr.updateIconErr = errors.New("icon link failed")
	if _, err := uc.UploadAvatar(ctx, userID, &models.FileUpload{Reader: bytes.NewReader([]byte("x")), Size: 1, ContentType: "image/png"}); !errors.Is(err, pr.updateIconErr) {
		t.Fatalf("icon update error = %v", err)
	}
	if len(fileClient.deletedIDs) != 1 || fileClient.deletedIDs[0] != fileID {
		t.Fatalf("uploaded file cleanup IDs = %v, want [%s]", fileClient.deletedIDs, fileID)
	}
}

func ptr(value string) *string { return &value }
