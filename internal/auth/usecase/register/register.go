package register

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"math/big"
	"strings"
	"time"

	"github.com/go-park-mail-ru/2026_2_se7en/internal/auth/models"
	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"
)

type PendingRepository interface {
	Mutate(context.Context, string, uuid.UUID, func(context.Context, *models.PendingRegistration) (*models.PendingRegistration, error)) error
}
type MailSender interface {
	SendCode(context.Context, string, string) error
}

type RegisterUsecaseImpl struct {
	userRepo    UserRepository
	profileRepo ProfileRepository
	pending     PendingRepository
	mail        MailSender
	now         func() time.Time
}

func NewRegisterUsecase(users UserRepository, profiles ProfileRepository, pending PendingRepository, mail MailSender) *RegisterUsecaseImpl {
	return &RegisterUsecaseImpl{userRepo: users, profileRepo: profiles, pending: pending, mail: mail, now: time.Now}
}

func (uc *RegisterUsecaseImpl) checkAvailable(ctx context.Context, user *models.User) error {
	exists, err := uc.userRepo.CheckEmailExist(ctx, user.Email)
	if err != nil {
		return err
	}
	if exists {
		return models.ErrEmailTaken
	}
	if user.Profile == nil {
		return models.ErrProfileRequired
	}
	exists, err = uc.profileRepo.CheckNicknameExist(ctx, user.Profile.Nickname)
	if err != nil {
		return err
	}
	if exists {
		return models.ErrNicknameTaken
	}
	return nil
}

func (uc *RegisterUsecaseImpl) Begin(ctx context.Context, user *models.User, password string) (*models.RegistrationChallenge, error) {
	user.Email = strings.ToLower(strings.TrimSpace(user.Email))
	var challenge *models.RegistrationChallenge
	err := uc.pending.Mutate(ctx, user.Email, uuid.Nil, func(ctx context.Context, old *models.PendingRegistration) (*models.PendingRegistration, error) {
		if old != nil && uc.now().Before(old.ResendAt) {
			return nil, models.ErrResendTooSoon
		}
		if err := uc.checkAvailable(ctx, user); err != nil {
			return nil, err
		}
		hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
		if err != nil {
			return nil, err
		}
		p := &models.PendingRegistration{ID: uuid.New(), User: user, PasswordHash: string(hash)}
		if err := uc.send(ctx, p); err != nil {
			return nil, err
		}
		challenge = p.Challenge()
		return p, nil
	})
	return challenge, err
}

func (uc *RegisterUsecaseImpl) Resend(ctx context.Context, id uuid.UUID) (*models.RegistrationChallenge, error) {
	var challenge *models.RegistrationChallenge
	err := uc.pending.Mutate(ctx, "", id, func(ctx context.Context, p *models.PendingRegistration) (*models.PendingRegistration, error) {
		if p == nil {
			return nil, models.ErrRegistrationNotFound
		}
		if uc.now().Before(p.ResendAt) {
			return nil, models.ErrResendTooSoon
		}
		if err := uc.checkAvailable(ctx, p.User); err != nil {
			return nil, err
		}
		if err := uc.send(ctx, p); err != nil {
			return nil, err
		}
		challenge = p.Challenge()
		return p, nil
	})
	return challenge, err
}

func (uc *RegisterUsecaseImpl) send(ctx context.Context, p *models.PendingRegistration) error {
	var code string
	for {
		n, err := rand.Int(rand.Reader, big.NewInt(1000000))
		if err != nil {
			return err
		}
		code = fmt.Sprintf("%06d", n.Int64())
		if p.CodeHash == "" || bcrypt.CompareHashAndPassword([]byte(p.CodeHash), []byte(code)) != nil {
			break
		}
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(code), bcrypt.DefaultCost)
	if err != nil {
		return err
	}
	if uc.mail == nil {
		return models.ErrMailUnavailable
	}
	if err := uc.mail.SendCode(ctx, p.User.Email, code); err != nil {
		return errors.Join(models.ErrMailUnavailable, err)
	}
	now := uc.now()
	p.CodeHash = string(hash)
	p.ExpiresAt = now.Add(models.RegistrationCodeTTL)
	p.ResendAt = now.Add(models.RegistrationResendInterval)
	p.Attempts = 0
	return nil
}

func (uc *RegisterUsecaseImpl) Verify(ctx context.Context, id uuid.UUID, code string) (*models.UserWithSession, error) {
	var result *models.UserWithSession
	var rejected error
	err := uc.pending.Mutate(ctx, "", id, func(ctx context.Context, p *models.PendingRegistration) (*models.PendingRegistration, error) {
		if p == nil {
			return nil, models.ErrRegistrationNotFound
		}
		if !uc.now().Before(p.ExpiresAt) {
			return nil, models.ErrCodeExpired
		}
		if p.Attempts >= models.RegistrationMaxAttempts {
			return nil, &models.RegistrationCodeError{Remaining: 0}
		}
		if bcrypt.CompareHashAndPassword([]byte(p.CodeHash), []byte(code)) != nil {
			p.Attempts++
			rejected = &models.RegistrationCodeError{Remaining: models.RegistrationMaxAttempts - p.Attempts}
			return p, nil
		}
		if err := uc.checkAvailable(ctx, p.User); err != nil {
			return nil, err
		}
		var err error
		result, err = uc.userRepo.CreateUserProfileAndSession(ctx, p.User, p.PasswordHash, uc.now().Add(models.SessionTTL))
		return nil, err
	})
	if err != nil {
		return nil, err
	}
	return result, rejected
}
