alter table message drop constraint chk_message_type, drop constraint chk_message_content_by_type;
alter table message add constraint chk_message_type check (type in ('text', 'sticker', 'attachment')),
    add constraint chk_message_content_by_type check (
        (type = 'text' and content is not null and char_length(content) <= 4096 and sticker_id is null)
        or (type = 'sticker' and sticker_id is not null and content is null)
        or (type = 'attachment' and (content is null or char_length(content) <= 4096) and sticker_id is null)
    );

alter table message add column if not exists client_message_id uuid, add column if not exists attachment_request jsonb;
create unique index if not exists idx_message_client_id on message(chat_id, user_id, client_message_id)
    where client_message_id is not null;

alter table attachment add column if not exists position integer, add column if not exists metadata jsonb;
create unique index if not exists idx_attachment_position on attachment(message_id, position) where position is not null;
create unique index if not exists idx_attachment_private_file on attachment(file_id) where metadata is not null;

create table if not exists attachment_upload (
    id uuid primary key,
    chat_id uuid not null,
    user_id uuid not null,
    metadata jsonb,
    expires_at timestamptz not null default now() + interval '24 hours'
);
create index if not exists idx_attachment_upload_expiration on attachment_upload(expires_at);
create index if not exists idx_attachment_upload_user on attachment_upload(user_id);
create index if not exists idx_attachment_deleted on attachment(deleted_at) where deleted_at is not null and metadata is not null;

---- create above / drop below ----

drop table attachment_upload;
drop index idx_attachment_position, idx_attachment_private_file, idx_attachment_deleted;
alter table attachment drop column position, drop column metadata;
drop index idx_message_client_id;
alter table message drop column client_message_id, drop column attachment_request;
-- Keep message history accessible to the old application.
update message set type = 'text', content = coalesce(content, '[Вложение]') where type = 'attachment';
alter table message drop constraint chk_message_type, drop constraint chk_message_content_by_type;
alter table message add constraint chk_message_type check (type in ('text', 'sticker')),
    add constraint chk_message_content_by_type check (
        (type = 'text' and content is not null and char_length(content) <= 4096 and sticker_id is null)
        or (type = 'sticker' and sticker_id is not null and content is null)
    );
