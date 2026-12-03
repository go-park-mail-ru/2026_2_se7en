alter table chat
    add column if not exists comments_enabled boolean not null default true;

create index if not exists idx_message_channel_comments
    on message (reply_to_message_id, created_at desc, id desc)
    where deleted_at is null;

---- create above / drop below ----

drop index if exists idx_message_channel_comments;

alter table chat
    drop column if exists comments_enabled;
