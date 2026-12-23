package profile

import (
	"errors"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/go-park-mail-ru/2026_2_se7en/internal/auth/models"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/pashagolub/pgxmock/v5"
)

func TestFindProfileByNickname(t *testing.T) {
	id, userID := uuid.New(), uuid.New()
	now := time.Now()
	failure := errors.New("profile lookup failed")
	for _, tc := range []struct {
		name            string
		rowErr, wantErr error
	}{
		{"existing user", nil, nil},
		{"missing user", pgx.ErrNoRows, models.ErrUserNotFound},
		{"database failure", failure, failure},
	} {
		t.Run(tc.name, func(t *testing.T) {
			pool, err := pgxmock.NewPool()
			if err != nil {
				t.Fatal(err)
			}
			defer pool.Close()
			repo := NewProfileRepository(pool, slog.New(slog.NewTextHandler(io.Discard, nil)))
			expected := pool.ExpectQuery("join app_user u on u.id = p.user_id where p.nickname = .* and u.deleted_at is null").WithArgs("nickname")
			if tc.rowErr == nil {
				expected.WillReturnRows(pgxmock.NewRows(profileColumns).AddRow(id, nil, userID, "nickname", "Name", nil, nil, now, now))
			} else {
				expected.WillReturnError(tc.rowErr)
			}
			got, err := repo.FindByNickname(t.Context(), "nickname")
			if tc.wantErr != nil {
				if got != nil || !errors.Is(err, tc.wantErr) {
					t.Fatalf("FindByNickname = %+v, %v", got, err)
				}
			} else if err != nil || got == nil || got.UserID != userID || got.ID != id || got.Nickname != "nickname" || got.FirstName != "Name" {
				t.Fatalf("FindByNickname = %+v, %v", got, err)
			}
			if err := pool.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestProfileRepositoryPropagatesDatabaseFailures(t *testing.T) {
	pool, err := pgxmock.NewPool()
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	repo := NewProfileRepository(pool, slog.New(slog.NewTextHandler(io.Discard, nil)))
	id, userID := uuid.New(), uuid.New()
	failure := errors.New("database unavailable")
	pool.ExpectQuery("from profile where user_id").WithArgs(userID).WillReturnError(failure)
	if got, err := repo.FindByUserID(t.Context(), userID); got != nil || !errors.Is(err, failure) {
		t.Fatalf("FindByUserID = %+v, %v", got, err)
	}
	pool.ExpectQuery("insert into profile").WithArgs((*uuid.UUID)(nil), userID, "nickname", "Name", (*string)(nil), (*string)(nil)).WillReturnError(failure)
	if got, err := repo.CreateProfile(t.Context(), nil, userID, "nickname", "Name", nil, nil); got != nil || !errors.Is(err, failure) {
		t.Fatalf("CreateProfile = %+v, %v", got, err)
	}
	pool.ExpectExec("update profile set nickname").WithArgs(id, "nickname", "Name", (*string)(nil), (*string)(nil)).WillReturnError(failure)
	if err := repo.Update(t.Context(), id, "nickname", "Name", nil, nil); !errors.Is(err, failure) {
		t.Fatalf("Update = %v", err)
	}
	if err := pool.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
