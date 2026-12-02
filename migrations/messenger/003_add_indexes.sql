-- messenger: add indexes for a new service database.

create unique index if not exists uq_user_in_chat_active
    on user_in_chat (user_id, chat_id)
    where deleted_at is null;

create index if not exists idx_chat_icon_id
    on chat (icon_id);

create index if not exists idx_user_in_chat_chat_id
    on user_in_chat (chat_id);

create index if not exists idx_user_in_chat_user_id
    on user_in_chat (user_id);

create index if not exists idx_user_in_chat_role_id
    on user_in_chat (role_id);

create index if not exists idx_message_chat_id
    on message (chat_id);

create index if not exists idx_message_user_id
    on message (user_id);

create index if not exists idx_message_reply_to
    on message (reply_to_message_id);

create index if not exists idx_message_sticker_id
    on message (sticker_id);

create index if not exists idx_message_edit_message_id
    on message_edit (message_id);

create index if not exists idx_message_reaction_user_id
    on message_reaction (user_id);

create index if not exists idx_attachment_message_id
    on attachment (message_id);

create index if not exists idx_attachment_file_id
    on attachment (file_id);

create index if not exists idx_sticker_file_id
    on sticker (file_id);
