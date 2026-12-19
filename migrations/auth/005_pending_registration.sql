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
