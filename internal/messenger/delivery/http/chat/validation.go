package chat

import (
	"github.com/go-park-mail-ru/2026_2_se7en/internal/infrastructure/http/httperrors"
	"github.com/go-park-mail-ru/2026_2_se7en/internal/messenger/delivery/http/validation"
	"github.com/google/uuid"
)

func (r *CreateDialogRequest) IsValid() []httperrors.ErrorDetail {
	var details []httperrors.ErrorDetail
	if r.PeerID == uuid.Nil {
		details = append(details, httperrors.ErrorDetail{Field: "peer_id", Reason: "invalid peer_id"})
	}

	return details
}

func (r *CreateGroupRequest) IsValid() []httperrors.ErrorDetail {
	var details []httperrors.ErrorDetail
	if detail := validation.ValidateChatName(r.Name); detail != nil {
		details = append(details, *detail)
	}

	if detail := validation.ValidateChatDescription(r.Description); detail != nil {
		details = append(details, *detail)
	}

	seen := make(map[uuid.UUID]struct{}, len(r.Members))
	for _, id := range r.Members {
		if id == uuid.Nil {
			return append(details, httperrors.ErrorDetail{Field: "members", Reason: "invalid user_id"})
		}

		if _, exists := seen[id]; exists {
			return append(details, httperrors.ErrorDetail{Field: "members", Reason: "Members must be unique"})
		}

		seen[id] = struct{}{}
	}

	return details
}

func (r *UpdateGroupRequest) IsValid() []httperrors.ErrorDetail {
	if r.Name == nil && !r.SetDescription && r.IsPublic == nil {
		return []httperrors.ErrorDetail{{Field: "name", Reason: "At least one field must be updated"}}
	}

	if r.Description != nil && !r.SetDescription {
		return []httperrors.ErrorDetail{{Field: "description", Reason: "Description update flag is required"}}
	}

	var details []httperrors.ErrorDetail
	if r.Name != nil {
		if detail := validation.ValidateChatName(*r.Name); detail != nil {
			details = append(details, *detail)
		}
	}

	if r.SetDescription {
		if detail := validation.ValidateChatDescription(r.Description); detail != nil {
			details = append(details, *detail)
		}
	}

	return details
}

func (r *AddMemberRequest) IsValid() []httperrors.ErrorDetail {
	if r.UserID == uuid.Nil {
		return []httperrors.ErrorDetail{{Field: "user_id", Reason: "invalid user_id"}}
	}

	return nil
}

func (r *CreateMessageRequest) IsValid() []httperrors.ErrorDetail {
	if r.Type == "attachment" {
		if r.ClientMessageID == uuid.Nil || len(r.UploadIDs) < 1 || len(r.UploadIDs) > 10 || r.StickerID != nil || (r.ReplyToMessageID != nil && *r.ReplyToMessageID == uuid.Nil) {
			return []httperrors.ErrorDetail{{Field: "upload_ids", Reason: "Invalid attachment message"}}
		}
		seen := map[uuid.UUID]bool{}
		for _, id := range r.UploadIDs {
			if id == uuid.Nil || seen[id] {
				return []httperrors.ErrorDetail{{Field: "upload_ids", Reason: "Upload IDs must be unique"}}
			}
			seen[id] = true
		}
		if r.Content != nil {
			return (&UpdateMessageRequest{Content: *r.Content, AttachmentCaption: true}).IsValid()
		}
		return nil
	}
	if len(r.UploadIDs) > 0 || r.ClientMessageID != uuid.Nil {
		return []httperrors.ErrorDetail{{Field: "upload_ids", Reason: "Attachments require type attachment"}}
	}

	if r.ReplyToMessageID != nil && *r.ReplyToMessageID == uuid.Nil {
		return []httperrors.ErrorDetail{{Field: "reply_to_message_id", Reason: "invalid reply_to_message_id"}}
	}

	if r.StickerID != nil && *r.StickerID == uuid.Nil {
		return []httperrors.ErrorDetail{{Field: "sticker_id", Reason: "invalid sticker_id"}}
	}

	if detail := validation.ValidateMessageFields(r.Type, r.Content, r.StickerID); detail != nil {
		return []httperrors.ErrorDetail{*detail}
	}

	return nil
}
