-- Fresh database schema for auth.
-- Cross-service IDs are stored as UUIDs without foreign keys.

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

alter table profile
    add constraint fk_profile_app_user
        foreign key (user_id) references app_user (id) on delete cascade;

alter table session
    add constraint fk_session_app_user
        foreign key (user_id) references app_user (id) on delete cascade;

alter table user_contact
    add constraint fk_user_contact_owner_app_user
        foreign key (user_id) references app_user (id) on delete cascade,
    add constraint fk_user_contact_contact_app_user
        foreign key (contact_user_id) references app_user (id) on delete cascade;

alter table profile
    add constraint uq_profile_user_id unique (user_id),
    add constraint uq_profile_nickname unique (nickname);

alter table app_user
    add constraint uq_app_user_phone_number unique (phone_number);

alter table user_contact
    add constraint uq_user_contact_pair unique (user_id, contact_user_id);

alter table app_user
    add constraint chk_app_user_email_format
        check (email ~* '^[A-Za-z0-9._%+-]+@[A-Za-z0-9.-]+\.[A-Za-z]{2,}$'),
    add constraint chk_app_user_email_length
        check (char_length(email) >= 5 and char_length(email) <= 254),
    add constraint chk_app_user_password_hash_length
        check (char_length(password_hash) >= 60),
    add constraint chk_app_user_phone_format
        check (phone_number is null or phone_number ~ '^\+?[0-9]{10,15}$'),
    add constraint chk_app_user_deleted_at
        check (deleted_at is null or deleted_at >= created_at);

alter table profile
    add constraint chk_profile_nickname_format
        check (nickname ~ '^[A-Za-z0-9_]{3,32}$'),
    add constraint chk_profile_first_name_length
        check (char_length(first_name) <= 64),
    add constraint chk_profile_last_name_length
        check (last_name is null or char_length(last_name) <= 64),
    add constraint chk_profile_bio_length
        check (bio is null or char_length(bio) <= 1000);

alter table session
    add constraint chk_session_expires
        check (expires_at > created_at);

alter table user_contact
    add constraint chk_user_contact_no_self
        check (user_id <> contact_user_id),
    add constraint chk_user_contact_pseudonym_length
        check (pseudonym is null or char_length(pseudonym) <= 64);

create unique index if not exists uq_app_user_email_active
    on app_user (email)
    where deleted_at is null;

create index if not exists idx_profile_icon_id
    on profile (icon_id);

create index if not exists idx_session_user_id
    on session (user_id);

create index if not exists idx_session_expires_at
    on session (expires_at);

create index if not exists idx_user_contact_user_id
    on user_contact (user_id);

create index if not exists idx_user_contact_contact_user_id
    on user_contact (contact_user_id);

create unique index if not exists uq_app_user_email_active_lower
    on app_user (lower(email))
    where deleted_at is null;

drop index if exists uq_app_user_email_active;

create table if not exists pending_registration (
    id uuid primary key,
    email text not null unique,
    user_data jsonb not null,
    password_hash text not null,
    code_hash text not null,
    expires_at timestamptz not null,
    resend_at timestamptz not null,
    attempts integer not null default 0 check (attempts between 0 and 5)
);
create index if not exists idx_pending_registration_expires_at on pending_registration (expires_at);
