package integration_test

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"net"
	"strings"
	"testing"
	"time"

	authfile "github.com/go-park-mail-ru/2026_2_se7en/internal/auth/client/file"
	authws "github.com/go-park-mail-ru/2026_2_se7en/internal/auth/client/ws"
	sessiongrpc "github.com/go-park-mail-ru/2026_2_se7en/internal/auth/delivery/grpc/session"
	usergrpc "github.com/go-park-mail-ru/2026_2_se7en/internal/auth/delivery/grpc/users"
	authmodel "github.com/go-park-mail-ru/2026_2_se7en/internal/auth/models"
	sessionusecase "github.com/go-park-mail-ru/2026_2_se7en/internal/auth/usecase/session"
	grpcmiddleware "github.com/go-park-mail-ru/2026_2_se7en/internal/infrastructure/grpc/middleware"
	filegrpc "github.com/go-park-mail-ru/2026_2_se7en/internal/media/delivery/grpc/file"
	mediamodel "github.com/go-park-mail-ru/2026_2_se7en/internal/media/model"
	"github.com/go-park-mail-ru/2026_2_se7en/internal/media/repository/localfile"
	avatarusecase "github.com/go-park-mail-ru/2026_2_se7en/internal/media/usecase/avatar"
	fileusecase "github.com/go-park-mail-ru/2026_2_se7en/internal/media/usecase/file"
	messengerfile "github.com/go-park-mail-ru/2026_2_se7en/internal/messenger/client/file"
	sessionclient "github.com/go-park-mail-ru/2026_2_se7en/internal/messenger/client/session"
	userclient "github.com/go-park-mail-ru/2026_2_se7en/internal/messenger/client/user"
	wsgrpc "github.com/go-park-mail-ru/2026_2_se7en/internal/messenger/delivery/grpc/ws"
	messengermodel "github.com/go-park-mail-ru/2026_2_se7en/internal/messenger/models"
	authv1 "github.com/go-park-mail-ru/2026_2_se7en/proto/auth/v1"
	mediav1 "github.com/go-park-mail-ru/2026_2_se7en/proto/media/v1"
	messengerv1 "github.com/go-park-mail-ru/2026_2_se7en/proto/messenger/v1"
	"github.com/google/uuid"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"
	"google.golang.org/grpc/test/bufconn"
)

func grpcConnection(t *testing.T, register func(*grpc.Server)) *grpc.ClientConn {
	t.Helper()
	listener := bufconn.Listen(1 << 20)
	server := grpc.NewServer(grpc.UnaryInterceptor(grpcmiddleware.RequestIDUnaryServerInterceptor))
	register(server)
	done := make(chan error, 1)
	go func() { done <- server.Serve(listener) }()
	t.Cleanup(func() {
		server.Stop()
		if err := <-done; err != nil && err != grpc.ErrServerStopped {
			t.Error(err)
		}
	})

	conn, err := grpc.NewClient("passthrough:///test",
		grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) {
			return listener.DialContext(ctx)
		}),
		grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithUnaryInterceptor(grpcmiddleware.RequestIDUnaryClientInterceptor),
	)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	return conn
}

type sessionStore func(uuid.UUID, bool) (*authmodel.SessionUser, error)

func (s sessionStore) CheckSession(_ context.Context, id uuid.UUID, extend bool, _ time.Time) (*authmodel.SessionUser, error) {
	return s(id, extend)
}

type profileLookup map[uuid.UUID]*authmodel.Profile

func (p profileLookup) GetProfile(_ context.Context, id uuid.UUID) (*authmodel.User, *authmodel.Profile, error) {
	if id == uuid.Nil {
		return nil, nil, errors.New("profile store unavailable")
	}
	if profile := p[id]; profile != nil {
		return nil, profile, nil
	}
	return nil, nil, authmodel.ErrProfileNotFound
}

func TestAuthRPCSessionAndProfileLookup(t *testing.T) {
	id, sessionID, missing := uuid.New(), uuid.New(), uuid.New()
	expires := time.Now().Add(time.Hour).UTC().Truncate(time.Second)
	lastName, avatarID := "Петрова", uuid.New()
	log := slog.Default()
	store := sessionStore(func(key uuid.UUID, extend bool) (*authmodel.SessionUser, error) {
		switch {
		case key == sessionID && extend:
			return &authmodel.SessionUser{UserID: id, ExpiresAt: expires}, nil
		case key == sessionID:
			return nil, nil
		case key == uuid.Nil:
			return nil, status.Error(codes.Unavailable, "auth temporarily unavailable")
		default:
			return nil, authmodel.ErrSessionNotFound
		}
	})
	connection := grpcConnection(t, func(s *grpc.Server) {
		authv1.RegisterSessionServiceServer(s, sessiongrpc.NewSessionServer(sessionusecase.NewUsecase(store), log))
		authv1.RegisterUserServiceServer(s, usergrpc.NewUsersDeliveryGrpcImpl(profileLookup{
			id: {ID: uuid.New(), UserID: id, Nickname: "lena", FirstName: "Елена", LastName: &lastName, IconID: &avatarID},
		}, log))
	})
	ctx := t.Context()
	sessions := sessionclient.NewSessionClient(connection, log)
	got, until, err := sessions.CheckSession(ctx, sessionID, true)
	if err != nil || got != id || !until.Equal(expires) {
		t.Fatalf("session = %v until %v, error %v", got, until, err)
	}
	if _, _, err := sessions.CheckSession(ctx, missing, false); !errors.Is(err, messengermodel.ErrSessionNotFound) {
		t.Fatalf("missing session: %v", err)
	}
	if _, _, err := sessions.CheckSession(ctx, sessionID, false); err == nil {
		t.Fatal("incomplete session accepted")
	}
	if _, _, err := sessions.CheckSession(ctx, uuid.Nil, false); err == nil {
		t.Fatal("backend failure accepted")
	}
	canceled, cancel := context.WithCancel(ctx)
	cancel()
	if _, _, err := sessions.CheckSession(canceled, sessionID, true); !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled session check: %v", err)
	}

	users := userclient.NewUserClient(connection, log)
	ids := []uuid.UUID{id, missing, id}
	profiles, err := users.GetProfiles(ctx, ids)
	if err != nil || len(profiles) != 1 || profiles[id] == nil || profiles[id].Nickname != "lena" {
		t.Fatalf("profiles = %v, error %v", profiles, err)
	}
	for _, query := range []string{" LENA ", "лена пет"} {
		matches, err := users.FilterIDByQuery(ctx, ids, query)
		if err != nil || len(matches) != 1 || matches[0] != id {
			t.Fatalf("matches for %q = %v, error %v", query, matches, err)
		}
	}
	if matches, err := users.FilterIDByQuery(ctx, ids, "other"); err != nil || len(matches) != 0 {
		t.Fatalf("non-matching query = %v, error %v", matches, err)
	}
	if _, err := users.GetProfiles(ctx, []uuid.UUID{uuid.Nil}); status.Code(err) != codes.Internal {
		t.Fatalf("profile failure: %v", err)
	}
	if _, err := users.FilterIDByQuery(ctx, []uuid.UUID{uuid.Nil}, "x"); status.Code(err) != codes.Internal {
		t.Fatalf("filter failure: %v", err)
	}
	raw := authv1.NewUserServiceClient(connection)
	if _, err := raw.GetProfiles(ctx, &authv1.GetProfilesRequest{UserIds: []string{"bad"}}); status.Code(err) != codes.InvalidArgument {
		t.Fatalf("malformed profile ID: %v", err)
	}
	if _, err := raw.FilterIDByQuery(ctx, &authv1.FilterIDByQueryRequest{RawUserIds: make([]string, 101)}); status.Code(err) != codes.InvalidArgument {
		t.Fatalf("oversized filter batch: %v", err)
	}
}

type presenceHub struct {
	online       uuid.UUID
	disconnected chan uuid.UUID
}

func (h presenceHub) IsOnline(id uuid.UUID) bool { return h.online == id }

func (h presenceHub) DisconnectSession(id uuid.UUID) uint32 {
	h.disconnected <- id
	return 1
}

func TestMessengerPresenceRPC(t *testing.T) {
	online, offline, sessionID := uuid.New(), uuid.New(), uuid.New()
	hub := presenceHub{online: online, disconnected: make(chan uuid.UUID, 1)}
	connection := grpcConnection(t, func(s *grpc.Server) {
		messengerv1.RegisterWSServiceServer(s, wsgrpc.NewWSDeliveryGrpcImpl(hub, slog.Default()))
	})
	client := authws.NewWSClient(connection, slog.Default())
	ctx := t.Context()
	states, err := client.GetOnlineStatus(ctx, []uuid.UUID{online, offline})
	if err != nil || len(states) != 2 || !states[online] || states[offline] {
		t.Fatalf("presence = %v, error %v", states, err)
	}
	if _, err := client.GetOnlineStatus(ctx, []uuid.UUID{uuid.Nil}); status.Code(err) != codes.InvalidArgument {
		t.Fatalf("invalid presence ID: %v", err)
	}
	client.DisconnectSession(uuid.Nil)
	client.DisconnectSession(sessionID)
	select {
	case got := <-hub.disconnected:
		if got != sessionID {
			t.Fatalf("disconnected %v, want %v", got, sessionID)
		}
	default:
		t.Fatal("session was not disconnected")
	}
}

type fileCatalog map[uuid.UUID]*mediamodel.File

func (c fileCatalog) Create(_ context.Context, url, filename, mimeType string) (*mediamodel.File, error) {
	file := &mediamodel.File{ID: uuid.New(), URL: url, Filename: filename, Type: mimeType, CreatedAt: time.Now()}
	c[file.ID] = file
	return file, nil
}

func (c fileCatalog) GetByID(_ context.Context, id uuid.UUID) (*mediamodel.File, error) {
	return c[id], nil
}

func (c fileCatalog) GetByIDs(_ context.Context, ids []uuid.UUID) ([]*mediamodel.File, error) {
	var files []*mediamodel.File
	for _, id := range ids {
		if file := c[id]; file != nil {
			files = append(files, file)
		}
	}
	return files, nil
}

func (c fileCatalog) Delete(_ context.Context, id uuid.UUID) (bool, error) {
	_, found := c[id]
	delete(c, id)
	return found, nil
}

func TestMediaRPCSharedByAuthAndMessenger(t *testing.T) {
	log := slog.Default()
	storage := localfile.NewLocalFileRepository(t.TempDir(), log)
	files := fileusecase.NewFileUsecase(fileCatalog{}, storage, log)
	avatars := avatarusecase.NewAvatarUsecase(files, log)
	connection := grpcConnection(t, func(s *grpc.Server) {
		mediav1.RegisterFileServiceServer(s, filegrpc.NewFileDeliveryGrpcImpl(avatars, files, log))
	})
	auth := authfile.NewFileClient(connection, log)
	messenger := messengerfile.NewFileClient(connection, log)
	ctx := t.Context()
	png := []byte("\x89PNG\r\n\x1a\navatar payload")
	avatar, err := auth.UploadAvatar(ctx, &authmodel.FileUpload{
		Reader: bytes.NewReader(png), Size: int64(len(png)), Filename: "auth.png", ContentType: "image/png",
	})
	if err != nil || avatar == nil || !strings.HasSuffix(avatar.URL, ".png") {
		t.Fatalf("auth upload = %v, error %v", avatar, err)
	}
	groupAvatar, err := messenger.UploadAvatar(ctx, &messengermodel.FileUpload{
		Reader: bytes.NewReader(png), Size: int64(len(png)), Filename: "group.png", ContentType: "image/png",
	})
	if err != nil || groupAvatar == nil || groupAvatar.ID == avatar.ID {
		t.Fatalf("messenger upload = %v, error %v", groupAvatar, err)
	}
	groupFiles, err := auth.GetFiles(ctx, []uuid.UUID{groupAvatar.ID, uuid.New()})
	if err != nil || len(groupFiles) != 1 || groupFiles[groupAvatar.ID] == nil || groupFiles[groupAvatar.ID].SizeBytes != int64(len(png)) {
		t.Fatalf("auth lookup = %v, error %v", groupFiles, err)
	}
	userFiles, err := messenger.GetFiles(ctx, []uuid.UUID{avatar.ID})
	if err != nil || len(userFiles) != 1 || userFiles[avatar.ID] == nil || userFiles[avatar.ID].URL != avatar.URL {
		t.Fatalf("messenger lookup = %v, error %v", userFiles, err)
	}
	if err := messenger.DeleteFile(ctx, avatar.ID); err != nil {
		t.Fatal(err)
	}
	if err := auth.DeleteFile(ctx, groupAvatar.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := storage.Size(ctx, avatar.URL); err == nil {
		t.Fatal("deleted avatar still exists on disk")
	}
	if files, err := auth.GetFiles(ctx, []uuid.UUID{avatar.ID, groupAvatar.ID}); err != nil || len(files) != 0 {
		t.Fatalf("deleted files = %v, error %v", files, err)
	}
	if err := auth.DeleteFile(ctx, groupAvatar.ID); err != nil {
		t.Fatalf("repeated delete: %v", err)
	}
	if _, err := messenger.UploadAvatar(ctx, &messengermodel.FileUpload{
		Reader: strings.NewReader("text"), Size: 4, ContentType: "image/png",
	}); status.Code(err) != codes.InvalidArgument {
		t.Fatalf("mismatched content type: %v", err)
	}
	raw := mediav1.NewFileServiceClient(connection)
	if _, err := raw.GetFiles(ctx, &mediav1.BatchGetFilesRequest{FileIds: []string{"bad"}}); status.Code(err) != codes.InvalidArgument {
		t.Fatalf("malformed file ID: %v", err)
	}
	if _, err := raw.DeleteFile(ctx, &mediav1.DeleteFileRequest{FileId: "bad"}); status.Code(err) != codes.InvalidArgument {
		t.Fatalf("malformed delete ID: %v", err)
	}
	if _, err := raw.UploadAvatar(ctx, &mediav1.UploadAvatarRequest{}); status.Code(err) != codes.InvalidArgument {
		t.Fatalf("empty upload: %v", err)
	}
}
