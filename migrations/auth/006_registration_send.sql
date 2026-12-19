alter table pending_registration
    add column if not exists send_id uuid not null default '00000000-0000-0000-0000-000000000000',
    add column if not exists send_until timestamptz not null default '1970-01-01 00:00:00+00';
