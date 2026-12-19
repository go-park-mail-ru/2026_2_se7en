create table if not exists attachment_file (
    id uuid primary key,
    original_name text not null,
    kind text not null check (kind in ('image', 'video', 'document')),
    mime_type text not null,
    size_bytes bigint not null check (size_bytes > 0),
    preview_size bigint not null default 0,
    width integer not null default 0,
    height integer not null default 0,
    duration_ms bigint not null default 0,
    created_at timestamptz not null default now()
);

---- create above / drop below ----

drop table if exists attachment_file;
