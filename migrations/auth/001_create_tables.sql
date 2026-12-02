-- auth: create tables for a new service database.

create table if not exists app_user (
    id uuid primary key default gen_random_uuid(),
    email text not null,
    password_hash text not null,
    phone_number text,
    created_at timestamptz not null default now(),
    updated_at timestamptz not null default now(),
    deleted_at timestamptz
);

create table if not exists profile (
    id uuid primary key default gen_random_uuid(),
    user_id uuid not null,
    icon_id uuid,
    nickname text not null,
    first_name text not null,
    last_name text,
    bio text,
    created_at timestamptz not null default now(),
    updated_at timestamptz not null default now()
);

create table if not exists session (
    id uuid primary key default gen_random_uuid(),
    user_id uuid not null,
    expires_at timestamptz not null,
    created_at timestamptz not null default now(),
    updated_at timestamptz not null default now()
);

create table if not exists user_contact (
    id uuid primary key default gen_random_uuid(),
    user_id uuid not null,
    contact_user_id uuid not null,
    pseudonym text,
    created_at timestamptz not null default now(),
    updated_at timestamptz not null default now()
);
