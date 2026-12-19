package chat

import (
	"context"
	"errors"

	"github.com/go-park-mail-ru/2026_2_se7en/internal/apperrors"
	"github.com/go-park-mail-ru/2026_2_se7en/internal/infrastructure/http/observability/logger"
	"github.com/go-park-mail-ru/2026_2_se7en/internal/messenger/models"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

func (r *ChatRepositoryImpl) CreateGroup(ctx context.Context, userID uuid.UUID, name string, description *string, members []uuid.UUID) (*models.ChatDetail, error) {
	return r.createCommunity(ctx, userID, name, description, members, models.ChatTypeGroup, false, false)
}

func (r *ChatRepositoryImpl) createCommunity(ctx context.Context, userID uuid.UUID, name string, description *string, members []uuid.UUID, chatType models.ChatType, public, commentsEnabled bool) (*models.ChatDetail, error) {
	if len(members)+1 > 100 {
		return nil, models.ErrChatMemberLimit
	}

	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return nil, apperrors.WrapDatabase(err)
	}
	defer tx.Rollback(ctx)

	const insertChat = `
		insert into chat (
			name,
			description,
			type,
			members_count, is_public, comments_enabled
		)
		values ($1, $2, $3, $4, $5, $6)
		returning id
	`

	var chatID uuid.UUID
	err = tx.QueryRow(ctx, insertChat, name, description, chatType, len(members)+1, public, commentsEnabled).Scan(&chatID)
	if err != nil {
		r.log.ErrorContext(ctx, "CreateGroup failed", logger.Error(err))
		return nil, apperrors.WrapDatabase(err)
	}

	creatorRole, err := role(ctx, tx, "creator")
	if err != nil {
		return nil, err
	}
	memberRole, err := role(ctx, tx, "member")
	if err != nil {
		return nil, err
	}

	const insertCreator = `
		insert into user_in_chat (
			user_id,
			chat_id,
			role_id
		)
		values ($1, $2, $3)
	`
	if _, err := tx.Exec(ctx, insertCreator, userID, chatID, creatorRole); err != nil {
		return nil, apperrors.WrapDatabase(err)
	}

	const insertMembers = `
		insert into user_in_chat (
			user_id,
			chat_id,
			role_id
		)
		select requested.user_id, $2, $3
		from unnest(
			$1::uuid[]
		) as requested(user_id)
	`
	if _, err := tx.Exec(ctx, insertMembers, members, chatID, memberRole); err != nil {
		return nil, apperrors.WrapDatabase(err)
	}

	detail, err := scanDetail(tx.QueryRow(ctx, sqlFindForUser, userID, chatID))
	if err != nil {
		return nil, err
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, apperrors.WrapDatabase(err)
	}
	return detail, nil
}

func (r *ChatRepositoryImpl) UpdateGroup(ctx context.Context, userID, chatID uuid.UUID, name, description *string, setDescription bool, public, commentsEnabled *bool) (*models.ChatDetail, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return nil, apperrors.WrapDatabase(err)
	}
	defer tx.Rollback(ctx)

	chatType, roleType, err := activeRole(ctx, tx, userID, chatID)
	if err != nil {
		return nil, err
	}
	if chatType != models.ChatTypeGroup && chatType != models.ChatTypeChannel {
		return nil, models.ErrChatNotFound
	}
	if roleType != models.ChatRoleCreator && roleType != models.ChatRoleAdmin {
		return nil, models.ErrChatPermissionDenied
	}

	if (public != nil || commentsEnabled != nil) && chatType != models.ChatTypeChannel {
		return nil, models.ErrInvalidChatOperation
	}
	if public != nil && roleType != models.ChatRoleCreator {
		return nil, models.ErrChatPermissionDenied
	}
	const updateGroup = `
		update chat
		set is_public = coalesce($5, is_public), comments_enabled = coalesce($6, comments_enabled), name = coalesce($2, name),
			description = case
				when $3 then $4
				else description
			end,
			updated_at = now()
		where id = $1
	`
	if _, err := tx.Exec(ctx, updateGroup, chatID, name, setDescription, description, public, commentsEnabled); err != nil {
		return nil, apperrors.WrapDatabase(err)
	}

	detail, err := scanDetail(tx.QueryRow(ctx, sqlFindForUser, userID, chatID))
	if err != nil {
		return nil, err
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, apperrors.WrapDatabase(err)
	}
	return detail, nil
}

func (r *ChatRepositoryImpl) UpdateGroupAvatar(ctx context.Context, userID, chatID, fileID uuid.UUID) (*models.ChatDetail, *uuid.UUID, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return nil, nil, apperrors.WrapDatabase(err)
	}
	defer tx.Rollback(ctx)

	chatType, roleType, err := activeRole(ctx, tx, userID, chatID)
	if err != nil {
		return nil, nil, err
	}
	if chatType != models.ChatTypeGroup && chatType != models.ChatTypeChannel {
		return nil, nil, models.ErrInvalidChatOperation
	}
	if roleType != models.ChatRoleCreator && roleType != models.ChatRoleAdmin {
		return nil, nil, models.ErrChatPermissionDenied
	}

	var previousFileID *uuid.UUID
	const findPreviousFile = `
		select icon_id
		from chat
		where id = $1
	`
	if err := tx.QueryRow(ctx, findPreviousFile, chatID).Scan(&previousFileID); err != nil {
		return nil, nil, apperrors.WrapDatabase(err)
	}

	const updateAvatar = `
		update chat
		set icon_id = $2,
			updated_at = now()
		where id = $1
	`
	if _, err := tx.Exec(ctx, updateAvatar, chatID, fileID); err != nil {
		return nil, nil, apperrors.WrapDatabase(err)
	}

	detail, err := scanDetail(tx.QueryRow(ctx, sqlFindForUser, userID, chatID))
	if err != nil {
		return nil, nil, err
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, nil, apperrors.WrapDatabase(err)
	}
	return detail, previousFileID, nil
}

func (r *ChatRepositoryImpl) GetListMembers(ctx context.Context, userID, chatID uuid.UUID) ([]models.ChatMember, error) {
	const query = `
		select member.user_id, role.type
		from user_in_chat member
		join chat_role role
			on role.id = member.role_id
		where member.chat_id = $1
			and member.deleted_at is null
			and exists (
				select 1
				from user_in_chat requester
				join chat c
					on c.id = requester.chat_id
					and c.deleted_at is null
				where requester.chat_id = $1
					and requester.user_id = $2
					and requester.deleted_at is null
			)
		order by role.type, member.user_id
	`

	rows, err := r.pool.Query(ctx, query, chatID, userID)
	if err != nil {
		return nil, apperrors.WrapDatabase(err)
	}
	defer rows.Close()

	members := make([]models.ChatMember, 0)
	for rows.Next() {
		var member models.ChatMember
		if err := rows.Scan(&member.UserID, &member.Role); err != nil {
			return nil, apperrors.WrapDatabase(err)
		}
		members = append(members, member)
	}

	if err := rows.Err(); err != nil {
		return nil, apperrors.WrapDatabase(err)
	}
	return members, nil
}

func (r *ChatRepositoryImpl) AddMember(ctx context.Context, userID, chatID, newUserID uuid.UUID) (*models.ChatMember, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return nil, apperrors.WrapDatabase(err)
	}
	defer tx.Rollback(ctx)

	chatType, roleType, err := activeRole(ctx, tx, userID, chatID)
	if err != nil {
		return nil, err
	}
	if chatType != models.ChatTypeGroup && chatType != models.ChatTypeChannel {
		return nil, models.ErrInvalidChatOperation
	}
	if roleType != models.ChatRoleCreator && roleType != models.ChatRoleAdmin {
		return nil, models.ErrChatPermissionDenied
	}

	if err := insertCommunityMember(ctx, tx, chatID, newUserID, chatType); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, apperrors.WrapDatabase(err)
	}

	return &models.ChatMember{
		UserID:   newUserID,
		Role:     "member",
		ChatType: chatType,
	}, nil
}

func insertCommunityMember(ctx context.Context, tx pgx.Tx, chatID, newUserID uuid.UUID, chatType models.ChatType) error {
	const memberExists = `
		select exists (
			select 1
			from user_in_chat
			where user_id = $1
				and chat_id = $2
				and deleted_at is null
		)
	`
	var exists bool
	if err := tx.QueryRow(ctx, memberExists, newUserID, chatID).Scan(&exists); err != nil {
		return apperrors.WrapDatabase(err)
	}
	if exists {
		return models.ErrChatMemberExists
	}

	const countMembers = `
		select count(*)
		from user_in_chat
		where chat_id = $1
			and deleted_at is null
	`
	var memberCount int
	if err := tx.QueryRow(ctx, countMembers, chatID).Scan(&memberCount); err != nil {
		return apperrors.WrapDatabase(err)
	}
	if memberCount >= 100 {
		return models.ErrChatMemberLimit
	}

	memberRole, err := role(ctx, tx, "member")
	if err != nil {
		return err
	}

	const insertMember = `
		insert into user_in_chat (
			user_id,
			chat_id,
			role_id,
			channel_read_at,
			channel_read_id
		)
		select $1, $2, $3, latest.created_at, latest.id
		from (select 1) seed
		left join lateral (
			select created_at, id
			from message
			where chat_id = $2 and $4 = 'channel'
			order by created_at desc, id desc
			limit 1
		) latest on true
	`
	if _, err := tx.Exec(ctx, insertMember, newUserID, chatID, memberRole, chatType); err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return models.ErrChatMemberExists
		}
		return apperrors.WrapDatabase(err)
	}

	const updateCount = `
		update chat
		set members_count = members_count + 1,
			updated_at = now()
		where id = $1
	`
	if _, err := tx.Exec(ctx, updateCount, chatID); err != nil {
		return apperrors.WrapDatabase(err)
	}

	return nil
}

func (r *ChatRepositoryImpl) UpdateMemberRole(ctx context.Context, userID, chatID, targetID uuid.UUID, newRole string) (*models.ChatMember, error) {
	if newRole != "admin" && newRole != "member" {
		return nil, models.ErrInvalidChatOperation
	}

	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return nil, apperrors.WrapDatabase(err)
	}
	defer tx.Rollback(ctx)

	chatType, actorRole, err := activeRole(ctx, tx, userID, chatID)
	if err != nil {
		return nil, err
	}
	if chatType != models.ChatTypeGroup && chatType != models.ChatTypeChannel {
		return nil, models.ErrInvalidChatOperation
	}
	if actorRole != models.ChatRoleCreator || targetID == userID {
		return nil, models.ErrChatPermissionDenied
	}

	const findTargetRole = `
		select role.type
		from user_in_chat member
		join chat_role role
			on role.id = member.role_id
		where member.chat_id = $1
			and member.user_id = $2
			and member.deleted_at is null
		for update of member
	`
	var targetRole string
	err = tx.QueryRow(ctx, findTargetRole, chatID, targetID).Scan(&targetRole)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, models.ErrChatMemberNotFound
	}
	if err != nil {
		return nil, apperrors.WrapDatabase(err)
	}
	if targetRole == "creator" {
		return nil, models.ErrChatPermissionDenied
	}

	if err := setMemberRole(ctx, tx, chatID, targetID, newRole); err != nil {
		return nil, err
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, apperrors.WrapDatabase(err)
	}

	return &models.ChatMember{
		UserID: targetID,
		Role:   newRole,
	}, nil
}

func (r *ChatRepositoryImpl) ChangeGroupCreator(ctx context.Context, userID, chatID, targetID uuid.UUID, leave bool) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return apperrors.WrapDatabase(err)
	}
	defer tx.Rollback(ctx)

	chatType, actorRole, err := activeRole(ctx, tx, userID, chatID)
	if err != nil {
		return err
	}
	if chatType != models.ChatTypeGroup {
		return models.ErrInvalidChatOperation
	}
	if actorRole != models.ChatRoleCreator || userID == targetID {
		return models.ErrChatPermissionDenied
	}

	if err := setMemberRole(ctx, tx, chatID, targetID, "creator"); err != nil {
		return err
	}
	if leave {
		err = removeCommunityMember(ctx, tx, chatID, userID)
	} else {
		err = setMemberRole(ctx, tx, chatID, userID, "member")
	}
	if err != nil {
		return err
	}
	return apperrors.WrapDatabase(tx.Commit(ctx))
}

func setMemberRole(ctx context.Context, tx pgx.Tx, chatID, targetID uuid.UUID, newRole string) error {
	const updateRole = `
		update user_in_chat member
		set role_id = role.id,
			updated_at = now()
		from chat_role role
		where member.chat_id = $1
			and member.user_id = $2
			and member.deleted_at is null
			and role.type = $3
	`
	updated, err := tx.Exec(ctx, updateRole, chatID, targetID, newRole)
	if err != nil {
		return apperrors.WrapDatabase(err)
	}
	if updated.RowsAffected() == 0 {
		return models.ErrChatMemberNotFound
	}
	return nil
}

func (r *ChatRepositoryImpl) RemoveMember(ctx context.Context, userID, chatID, targetID uuid.UUID) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return apperrors.WrapDatabase(err)
	}
	defer tx.Rollback(ctx)

	chatType, actorRole, err := activeRole(ctx, tx, userID, chatID)
	if err != nil {
		return err
	}
	if chatType != models.ChatTypeGroup && chatType != models.ChatTypeChannel {
		return models.ErrInvalidChatOperation
	}

	const findTargetRole = `
		select role.type
		from user_in_chat member
		join chat_role role
			on role.id = member.role_id
		where member.chat_id = $1
			and member.user_id = $2
			and member.deleted_at is null
	`
	var targetRole string
	err = tx.QueryRow(ctx, findTargetRole, chatID, targetID).Scan(&targetRole)
	if errors.Is(err, pgx.ErrNoRows) {
		return models.ErrChatMemberNotFound
	}
	if err != nil {
		return apperrors.WrapDatabase(err)
	}

	if targetRole == "creator" {
		return models.ErrChatPermissionDenied
	}
	if targetID != userID && actorRole != models.ChatRoleCreator && (actorRole != models.ChatRoleAdmin || targetRole == "admin") {
		return models.ErrChatPermissionDenied
	}

	if err := removeCommunityMember(ctx, tx, chatID, targetID); err != nil {
		return err
	}
	return apperrors.WrapDatabase(tx.Commit(ctx))
}

func removeCommunityMember(ctx context.Context, tx pgx.Tx, chatID, targetID uuid.UUID) error {
	const removeMember = `
		update user_in_chat
		set deleted_at = now(),
			updated_at = now()
		where chat_id = $1
			and user_id = $2
			and deleted_at is null
	`
	removed, err := tx.Exec(ctx, removeMember, chatID, targetID)
	if err != nil {
		return apperrors.WrapDatabase(err)
	}
	if removed.RowsAffected() == 0 {
		return models.ErrChatMemberNotFound
	}

	const updateCount = `
		update chat
		set members_count = members_count - 1,
			updated_at = now()
		where id = $1
	`
	if _, err := tx.Exec(ctx, updateCount, chatID); err != nil {
		return apperrors.WrapDatabase(err)
	}
	return nil
}
