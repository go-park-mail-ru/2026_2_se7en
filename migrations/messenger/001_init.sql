-- Fresh database schema for messenger.
-- Cross-service IDs are stored as UUIDs without foreign keys.

-- Roles are reference data required when creating a chat.

create table if not exists chat_role (
    id uuid primary key default gen_random_uuid(),
    type text not null,
    created_at timestamptz not null default now(),
    updated_at timestamptz not null default now()
);

create table if not exists chat (
    id uuid primary key default gen_random_uuid(),
    icon_id uuid,
    name text not null,
    description text,
    type text not null,
    is_public boolean not null default false,
    comments_enabled boolean not null default true,
    members_count integer not null default 0,
    created_at timestamptz not null default now(),
    updated_at timestamptz not null default now(),
    deleted_at timestamptz
);

create table if not exists user_in_chat (
    id uuid primary key default gen_random_uuid(),
    user_id uuid not null,
    chat_id uuid not null,
    role_id uuid not null,
    created_at timestamptz not null default now(),
    updated_at timestamptz not null default now(),
    deleted_at timestamptz,
    is_muted boolean not null default false,
    channel_read_at timestamptz,
    channel_read_id uuid constraint chk_channel_read_position
        check ((channel_read_at is null) = (channel_read_id is null))
);

create table if not exists sticker (
    id uuid primary key default gen_random_uuid(),
    file_id uuid not null,
    emoji text not null,
    created_at timestamptz not null default now(),
    updated_at timestamptz not null default now()
);

create table if not exists message (
    id uuid primary key default gen_random_uuid(),
    user_id uuid not null,
    chat_id uuid not null,
    reply_to_message_id uuid,
    sticker_id uuid,
    content text,
    is_edited boolean not null default false,
    type text not null,
    created_at timestamptz not null default now(),
    updated_at timestamptz not null default now(),
    deleted_at timestamptz
);

create table if not exists attachment (
    id uuid primary key default gen_random_uuid(),
    file_id uuid not null,
    message_id uuid not null,
    created_at timestamptz not null default now(),
    updated_at timestamptz not null default now(),
    deleted_at timestamptz
);

create table if not exists message_edit (
    id uuid primary key default gen_random_uuid(),
    message_id uuid not null,
    content text not null,
    created_at timestamptz not null default now(),
    updated_at timestamptz not null default now()
);

create table if not exists message_reaction (
    id uuid primary key default gen_random_uuid(),
    message_id uuid not null,
    user_id uuid not null,
    emoji text not null,
    created_at timestamptz not null default now(),
    updated_at timestamptz not null default now()
);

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
        foreign key (sticker_id) references sticker (id) on delete set null;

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

alter table message
    add column if not exists is_read boolean not null default false;

insert into chat_role (type) values ('creator'), ('admin'), ('member');

create index if not exists idx_message_chat_position
    on message (chat_id, created_at desc, id desc);

create table if not exists message_hidden_for_user (
    message_id uuid not null references message(id) on delete cascade,
    user_id uuid not null,
    created_at timestamptz not null default now(),
    updated_at timestamptz not null default now(),
    primary key (message_id, user_id)
);

create index if not exists idx_message_hidden_for_user_user_id
    on message_hidden_for_user (user_id, message_id);

alter table message drop constraint chk_message_type, drop constraint chk_message_content_by_type;
alter table message add constraint chk_message_type check (type in ('text', 'sticker', 'attachment')),
    add constraint chk_message_content_by_type check (
        (type = 'text' and content is not null and char_length(content) <= 4096 and sticker_id is null)
        or (type = 'sticker' and sticker_id is not null and content is null)
        or (type = 'attachment' and (content is null or char_length(content) <= 4096) and sticker_id is null)
    );

alter table message add column client_message_id uuid, add column attachment_request jsonb;
create unique index idx_message_client_id on message(chat_id, user_id, client_message_id)
    where client_message_id is not null;

alter table attachment add column position integer, add column metadata jsonb;
create unique index idx_attachment_position on attachment(message_id, position) where position is not null;
create unique index idx_attachment_private_file on attachment(file_id) where metadata is not null;

create table attachment_upload (
    id uuid primary key,
    chat_id uuid not null,
    user_id uuid not null,
    metadata jsonb,
    expires_at timestamptz not null default now() + interval '24 hours'
);
create index idx_attachment_upload_expiration on attachment_upload(expires_at);
create index idx_attachment_upload_user on attachment_upload(user_id);
create index idx_attachment_deleted on attachment(deleted_at) where deleted_at is not null and metadata is not null;
