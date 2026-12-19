package chat

import (
	"context"
	"sort"
	"time"

	"github.com/go-park-mail-ru/2026_2_se7en/internal/infrastructure/http/observability/logger"
	"github.com/go-park-mail-ru/2026_2_se7en/internal/messenger/models"
	"github.com/google/uuid"
)

func (uc *ChatUsecaseImpl) UploadGroupAvatar(ctx context.Context, userID, chatID uuid.UUID, upload *models.FileUpload) (*models.ChatDetail, error) {
	current, err := uc.repo.GetChat(ctx, userID, chatID)
	if err != nil {
		return nil, err
	}
	if kind := models.ChatType(current.Chat.Type); kind != models.ChatTypeGroup && kind != models.ChatTypeChannel {
		return nil, models.ErrInvalidChatOperation
	}
	if current.Role != "creator" && current.Role != "admin" {
		return nil, models.ErrChatPermissionDenied
	}

	file, err := uc.fileClient.UploadAvatar(ctx, upload)
	if err != nil {
		return nil, err
	}

	detail, previousFileID, err :=
		uc.repo.UpdateGroupAvatar(ctx, userID, chatID, file.ID)
	if err != nil {
		cleanupCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if cleanupErr := uc.fileClient.DeleteFile(cleanupCtx, file.ID); cleanupErr != nil {
			uc.log.WarnContext(ctx, "could not remove unused group avatar", logger.Error(cleanupErr))
		}
		return nil, err
	}

	detail.IconURL = &file.URL

	if previousFileID != nil && *previousFileID != file.ID {
		cleanupCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := uc.fileClient.DeleteFile(cleanupCtx, *previousFileID); err != nil {
			uc.log.WarnContext(ctx, "could not remove previous group avatar", logger.Error(err))
		}
	}

	return detail, nil
}

func (uc *ChatUsecaseImpl) CreateGroup(ctx context.Context, userID uuid.UUID, name string, description *string, members []uuid.UUID) (*models.ChatDetail, error) {
	if len(members)+1 > 100 {
		return nil, models.ErrChatMemberLimit
	}

	seen := make(
		map[uuid.UUID]struct{},
		len(members)+1,
	)
	seen[userID] = struct{}{}

	for _, memberID := range members {
		if memberID == uuid.Nil {
			return nil, models.ErrUserNotFound
		}
		if _, exists := seen[memberID]; exists {
			return nil, models.ErrChatMemberExists
		}
		seen[memberID] = struct{}{}
	}

	profiles, err := uc.userClient.GetProfiles(ctx, members)
	if err != nil {
		return nil, err
	}
	for _, memberID := range members {
		if profiles[memberID] == nil {
			return nil, models.ErrUserNotFound
		}
	}

	return uc.repo.CreateGroup(ctx, userID, name, description, members)
}

func (uc *ChatUsecaseImpl) UpdateGroup(ctx context.Context, userID, chatID uuid.UUID, name, description *string, setDescription bool, public, commentsEnabled *bool) (*models.ChatDetail, error) {
	detail, err := uc.repo.UpdateGroup(ctx, userID, chatID, name, description, setDescription, public, commentsEnabled)
	if err != nil {
		return nil, err
	}
	if detail.Chat.IconID == nil {
		return detail, nil
	}

	files, err := uc.fileClient.GetFiles(
		ctx,
		[]uuid.UUID{*detail.Chat.IconID},
	)
	if err != nil {
		uc.log.WarnContext(ctx, "could not load group avatar URL", logger.Error(err))
		return detail, nil
	}
	if file := files[*detail.Chat.IconID]; file != nil {
		detail.IconURL = &file.URL
	}

	return detail, nil
}

func (uc *ChatUsecaseImpl) GetListMembers(ctx context.Context, userID, chatID uuid.UUID) ([]models.ChatMember, error) {
	if _, err := uc.repo.GetChat(ctx, userID, chatID); err != nil {
		return nil, err
	}

	members, err := uc.repo.GetListMembers(ctx, userID, chatID)
	if err != nil {
		return nil, err
	}
	if len(members) == 0 {
		return members, nil
	}

	ids := make([]uuid.UUID, 0, len(members))
	for _, member := range members {
		ids = append(ids, member.UserID)
	}

	profiles, err := uc.userClient.GetProfiles(ctx, ids)
	if err != nil {
		return nil, err
	}

	for i := range members {
		members[i].Profile = profiles[members[i].UserID]
	}

	sort.SliceStable(
		members,
		func(i, j int) bool {
			if members[i].Role != members[j].Role {
				return members[i].Role < members[j].Role
			}

			var left string
			if members[i].Profile != nil {
				left = members[i].Profile.Nickname
			}

			var right string
			if members[j].Profile != nil {
				right = members[j].Profile.Nickname
			}

			if left != right {
				return left < right
			}
			return members[i].UserID.String() <
				members[j].UserID.String()
		},
	)

	return members, nil
}

func (uc *ChatUsecaseImpl) AddMember(ctx context.Context, userID, chatID, newUserID uuid.UUID) (*models.ChatMember, error) {
	current, err := uc.repo.GetChat(ctx, userID, chatID)
	if err != nil {
		return nil, err
	}
	if current.Chat.Type != string(models.ChatTypeGroup) && current.Chat.Type != string(models.ChatTypeChannel) {
		return nil, models.ErrInvalidChatOperation
	}
	if current.Role != "creator" && current.Role != "admin" {
		return nil, models.ErrChatPermissionDenied
	}

	profiles, err := uc.userClient.GetProfiles(
		ctx,
		[]uuid.UUID{newUserID},
	)
	if err != nil {
		return nil, err
	}
	profile := profiles[newUserID]
	if profile == nil {
		return nil, models.ErrUserNotFound
	}

	member, err := uc.repo.AddMember(ctx, userID, chatID, newUserID)
	if err != nil {
		return nil, err
	}
	member.Profile = profile
	return member, nil
}

func (uc *ChatUsecaseImpl) UpdateMemberRole(ctx context.Context, userID, chatID, targetID uuid.UUID, role string) (*models.ChatMember, error) {
	current, err := uc.repo.GetChat(ctx, userID, chatID)
	if err != nil {
		return nil, err
	}
	if current.Chat.Type != "group" {
		return nil, models.ErrInvalidChatOperation
	}
	if current.Role != "creator" || targetID == userID {
		return nil, models.ErrChatPermissionDenied
	}

	profiles, err := uc.userClient.GetProfiles(
		ctx,
		[]uuid.UUID{targetID},
	)
	if err != nil {
		return nil, err
	}
	profile := profiles[targetID]
	if profile == nil {
		return nil, models.ErrUserNotFound
	}

	member, err := uc.repo.UpdateMemberRole(ctx, userID, chatID, targetID, role)
	if err != nil {
		return nil, err
	}
	member.Profile = profile
	return member, nil
}

func (uc *ChatUsecaseImpl) ChangeGroupCreator(ctx context.Context, userID, chatID, targetID uuid.UUID, leave bool) error {
	return uc.repo.ChangeGroupCreator(ctx, userID, chatID, targetID, leave)
}

func (uc *ChatUsecaseImpl) RemoveMember(ctx context.Context, userID, chatID, targetID uuid.UUID) error {
	return uc.repo.RemoveMember(ctx, userID, chatID, targetID)
}
