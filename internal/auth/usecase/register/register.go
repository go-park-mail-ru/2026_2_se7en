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
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return nil, err
	}
	p := &models.PendingRegistration{ID: uuid.New(), User: user, PasswordHash: string(hash)}
	p, sendID, err := uc.prepareSend(ctx, user.Email, uuid.Nil, p)
	if err != nil {
		return nil, err
	}
	return uc.sendAndSave(ctx, p, sendID)
}

func (uc *RegisterUsecaseImpl) Resend(ctx context.Context, id uuid.UUID) (*models.RegistrationChallenge, error) {
	p, sendID, err := uc.prepareSend(ctx, "", id, nil)
	if err != nil {
		return nil, err
	}
	return uc.sendAndSave(ctx, p, sendID)
}

func (uc *RegisterUsecaseImpl) prepareSend(ctx context.Context, email string, id uuid.UUID, next *models.PendingRegistration) (*models.PendingRegistration, uuid.UUID, error) {
	sendID := uuid.New()
	err := uc.pending.Mutate(ctx, email, id, func(ctx context.Context, old *models.PendingRegistration) (*models.PendingRegistration, error) {
		if old == nil && next == nil {
			return nil, models.ErrRegistrationNotFound
		}
		now := uc.now()
		if old != nil && (now.Before(old.ResendAt) || now.Before(old.SendUntil)) {
			return nil, models.ErrResendTooSoon
		}
		if next == nil {
			copy := *old
			next = &copy
		}
		if err := uc.checkAvailable(ctx, next.User); err != nil {
			return nil, err
		}
		if old == nil {
			copy := *next
			old = &copy
			old.ExpiresAt = now
			old.ResendAt = now
		}
		next.CodeHash = old.CodeHash
		old.SendID = sendID
		old.SendUntil = now.Add(30 * time.Second)
		return old, nil
	})
	return next, sendID, err
}

func (uc *RegisterUsecaseImpl) sendAndSave(ctx context.Context, p *models.PendingRegistration, sendID uuid.UUID) (*models.RegistrationChallenge, error) {
	sendErr := uc.send(ctx, p)
	finishCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	var challenge *models.RegistrationChallenge
	err := uc.pending.Mutate(finishCtx, p.User.Email, uuid.Nil, func(ctx context.Context, old *models.PendingRegistration) (*models.PendingRegistration, error) {
		if old == nil {
			return nil, models.ErrRegistrationNotFound
		}
		if old.SendID != sendID || !uc.now().Before(old.SendUntil) {
			return nil, models.ErrMailUnavailable
		}
		old.SendID = uuid.Nil
		old.SendUntil = time.Time{}
		if sendErr == nil {
			sendErr = uc.checkAvailable(ctx, p.User)
		}
		if sendErr != nil {
			if old.CodeHash == "" {
				return nil, nil
			}
			return old, nil
		}
		p.SendID = uuid.Nil
		p.SendUntil = time.Time{}
		challenge = p.Challenge()
		return p, nil
	})
	if err != nil {
		return nil, err
	}
	return challenge, sendErr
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
