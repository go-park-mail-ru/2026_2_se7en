package register

import (
	"context"
	"github.com/go-park-mail-ru/2026_2_se7en/internal/auth/models"
	"time"
)

type UserRepository interface {
	CheckEmailExist(context.Context, string) (bool, error)
	CreateUserProfileAndSession(context.Context, *models.User, string, time.Time) (*models.UserWithSession, error)
}
type ProfileRepository interface {
	CheckNicknameExist(context.Context, string) (bool, error)
}
