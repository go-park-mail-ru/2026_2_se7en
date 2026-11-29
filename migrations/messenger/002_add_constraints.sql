-- messenger: add constraints for a new service database.

alter table user_in_chat
    add constraint fk_user_in_chat_chat
        foreign key (chat_id) references chat (id) on delete cascade,
    add constraint fk_user_in_chat_role
        foreign key (role_id) references chat_role (id) on delete restrict;

alter table message
    add constraint fk_message_chat
        foreign key (chat_id) references chat (id) on delete cascade,
    add constraint fk_message_reply_to
        foreign key (reply_to_message_id) references message (id) on delete set null,
    add constraint fk_message_sticker
        foreign key (sticker_id) references sticker (id) on delete restrict;

alter table attachment
    add constraint fk_attachment_message
        foreign key (message_id) references message (id) on delete cascade;

alter table message_edit
    add constraint fk_message_edit_message
        foreign key (message_id) references message (id) on delete cascade;

alter table message_reaction
    add constraint fk_message_reaction_message
        foreign key (message_id) references message (id) on delete cascade;

alter table chat_role
    add constraint uq_chat_role_type unique (type);

alter table message_reaction
    add constraint uq_message_reaction unique (message_id, user_id, emoji);

alter table chat_role
    add constraint chk_chat_role_type
        check (type in ('creator', 'admin', 'member'));

alter table chat
    add constraint chk_chat_type
        check (type in ('dialog', 'group', 'channel')),
    add constraint chk_chat_members_count
        check (members_count >= 0),
    add constraint chk_chat_name_length
        check (char_length(name) <= 128),
    add constraint chk_chat_description_length
        check (description is null or char_length(description) <= 500),
    add constraint chk_chat_deleted_at
        check (deleted_at is null or deleted_at >= created_at);

alter table user_in_chat
    add constraint chk_user_in_chat_deleted_at
        check (deleted_at is null or deleted_at >= created_at);

alter table sticker
    add constraint chk_sticker_emoji_length
        check (char_length(emoji) between 1 and 16);

alter table message
    add constraint chk_message_type
        check (type in ('text', 'sticker')),
    add constraint chk_message_content_by_type
        check (
            (type = 'text' and content is not null and char_length(content) <= 4096 and sticker_id is null)
            or (type = 'sticker' and sticker_id is not null and content is null)
        ),
    add constraint chk_message_no_self_reply
        check (reply_to_message_id is null or reply_to_message_id <> id),
    add constraint chk_message_deleted_at
        check (deleted_at is null or deleted_at >= created_at);

alter table attachment
    add constraint chk_attachment_deleted_at
        check (deleted_at is null or deleted_at >= created_at);

alter table message_edit
    add constraint chk_message_edit_content_not_empty
        check (char_length(content) > 0);

alter table message_reaction
    add constraint chk_message_reaction_emoji_length
        check (char_length(emoji) between 1 and 16);

alter table chat
    add constraint chk_chat_name_required_for_group_channel
        check (type = 'dialog' or name is not null);
