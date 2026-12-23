package users

import (
	"errors"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/go-park-mail-ru/2026_2_se7en/internal/auth/models"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/pashagolub/pgxmock/v5"
)

func TestCreateUserProfileAndSessionRollsBackOnFailure(t *testing.T) {
	id, profileID, sessionID := uuid.New(), uuid.New(), uuid.New()
	now, expires := time.Now(), time.Now().Add(time.Hour)
	user := &models.User{Email: "new@example.org", Profile: &models.Profile{Nickname: "newnick", FirstName: "Name"}}
	failure := errors.New("database unavailable")
	for _, tc := range []struct {
		name                                                          string
		beginErr, userErr, profileErr, sessionErr, commitErr, wantErr error
	}{
		{name: "begin failed", beginErr: failure, wantErr: failure},
		{name: "user insert failed", userErr: failure, wantErr: failure},
		{name: "nickname conflict", profileErr: &pgconn.PgError{Code: "23505", ConstraintName: "uq_profile_nickname"}, wantErr: models.ErrNicknameTaken},
		{name: "profile insert failed", profileErr: failure, wantErr: failure},
		{name: "session insert failed", sessionErr: failure, wantErr: failure},
		{name: "commit failed", commitErr: failure, wantErr: failure},
	} {
		t.Run(tc.name, func(t *testing.T) {
			pool, err := pgxmock.NewPool()
			if err != nil {
				t.Fatal(err)
			}
			defer pool.Close()
			repo := NewUsersRepository(pool, slog.New(slog.NewTextHandler(io.Discard, nil)))
			begin := pool.ExpectBegin()
			if tc.beginErr != nil {
				begin.WillReturnError(tc.beginErr)
			} else {
				u := pool.ExpectQuery("insert into app_user").WithArgs(user.Email, "hash", (*string)(nil))
				if tc.userErr != nil {
					u.WillReturnError(tc.userErr)
				} else {
					u.WillReturnRows(pgxmock.NewRows(userColumns).AddRow(id, user.Email, "hash", nil, now, now, nil))
					p := pool.ExpectQuery("insert into profile").WithArgs((*uuid.UUID)(nil), id, user.Profile.Nickname, user.Profile.FirstName, (*string)(nil), (*string)(nil))
					if tc.profileErr != nil {
						p.WillReturnError(tc.profileErr)
					} else {
						p.WillReturnRows(pgxmock.NewRows(userProfileColumns).AddRow(profileID, nil, id, user.Profile.Nickname, user.Profile.FirstName, nil, nil, now, now))
						s := pool.ExpectQuery("insert into session").WithArgs(id, expires)
						if tc.sessionErr != nil {
							s.WillReturnError(tc.sessionErr)
						} else {
							s.WillReturnRows(pgxmock.NewRows([]string{"id"}).AddRow(sessionID))
							pool.ExpectCommit().WillReturnError(tc.commitErr)
						}
					}
				}
				pool.ExpectRollback()
			}
			got, err := repo.CreateUserProfileAndSession(t.Context(), user, "hash", expires)
			if got != nil || !errors.Is(err, tc.wantErr) {
				t.Fatalf("CreateUserProfileAndSession = %+v, %v, want %v", got, err, tc.wantErr)
			}
			if err := pool.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestUserRepositoryPropagatesDatabaseFailures(t *testing.T) {
	pool, err := pgxmock.NewPool()
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	repo := NewUsersRepository(pool, slog.New(slog.NewTextHandler(io.Discard, nil)))
	id := uuid.New()
	failure := errors.New("database unavailable")
	pool.ExpectQuery("where email = ").WithArgs("user@example.org").WillReturnError(failure)
	if got, err := repo.FindByEmail(t.Context(), "user@example.org"); got != nil || !errors.Is(err, failure) {
		t.Fatalf("FindByEmail = %+v, %v", got, err)
	}
	pool.ExpectQuery("insert into app_user").WithArgs("user@example.org", "hash", (*string)(nil)).WillReturnError(failure)
	if got, err := repo.CreateUser(t.Context(), "user@example.org", "hash", nil); got != nil || !errors.Is(err, failure) {
		t.Fatalf("CreateUser = %+v, %v", got, err)
	}
	pool.ExpectExec("delete from app_user").WithArgs(id).WillReturnError(failure)
	if err := repo.DeleteUser(t.Context(), id); !errors.Is(err, failure) {
		t.Fatalf("DeleteUser = %v", err)
	}
	pool.ExpectExec("update app_user set email").WithArgs(id, "new@example.org").WillReturnError(failure)
	if err := repo.UpdateEmail(t.Context(), id, "new@example.org"); !errors.Is(err, failure) {
		t.Fatalf("UpdateEmail = %v", err)
	}
	pool.ExpectExec("update app_user set phone_number").WithArgs(id, (*string)(nil)).WillReturnError(failure)
	if err := repo.UpdatePhone(t.Context(), id, nil); !errors.Is(err, failure) {
		t.Fatalf("UpdatePhone = %v", err)
	}
	pool.ExpectExec("update app_user set password_hash").WithArgs(id, "new-hash").WillReturnError(failure)
	if err := repo.UpdatePassword(t.Context(), id, "new-hash"); !errors.Is(err, failure) {
		t.Fatalf("UpdatePassword = %v", err)
	}
	if err := pool.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
