-- media: create tables for a new service database.

create table if not exists file (
    id uuid primary key default gen_random_uuid(),
    url text not null,
    filename text not null,
    type text not null,
    created_at timestamptz not null default now(),
    updated_at timestamptz not null default now()
);
