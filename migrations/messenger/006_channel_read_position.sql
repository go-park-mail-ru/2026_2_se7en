alter table user_in_chat
    add column if not exists channel_read_at timestamptz,
    add column if not exists channel_read_id uuid
        constraint chk_channel_read_position
        check ((channel_read_at is null) = (channel_read_id is null));

create index if not exists idx_message_chat_position
    on message (chat_id, created_at desc, id desc);

---- create above / drop below ----

drop index if exists idx_message_chat_position;

alter table user_in_chat
    drop column if exists channel_read_id,
    drop column if exists channel_read_at;
