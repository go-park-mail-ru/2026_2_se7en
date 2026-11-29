package session

import (
	"github.com/go-park-mail-ru/2026_2_se7en/internal/auth/models"
	authv1 "github.com/go-park-mail-ru/2026_2_se7en/proto/auth/v1"
	"google.golang.org/protobuf/types/known/timestamppb"
)

func ModelToCheckSessionResponse(sessionUser *models.SessionUser) *authv1.CheckSessionResponse {
	if sessionUser == nil {
		return nil
	}

	return &authv1.CheckSessionResponse{
		UserId:    sessionUser.UserID.String(),
		ExpiresAt: timestamppb.New(sessionUser.ExpiresAt),
	}
}
