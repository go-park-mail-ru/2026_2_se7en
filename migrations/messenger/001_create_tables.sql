-- messenger: create tables for a new service database.

create table if not exists chat_role (
    id uuid primary key default gen_random_uuid(),
    type text not null,
    created_at timestamptz not null default now(),
    updated_at timestamptz not null default now()
);

create table if not exists chat (
    id uuid primary key default gen_random_uuid(),
    icon_id uuid,
    name text,
    description text,
    type text not null,
    is_public boolean not null default false,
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
    deleted_at timestamptz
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
    is_read boolean not null default false,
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
