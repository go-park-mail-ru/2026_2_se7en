-- Fresh database schema for media.
-- Cross-service IDs are stored as UUIDs without foreign keys.

create table if not exists file (
    id uuid primary key default gen_random_uuid(),
    url text not null,
    filename text not null,
    type text not null,
    created_at timestamptz not null default now(),
    updated_at timestamptz not null default now()
);

alter table file
    add constraint uq_file_url unique (url);

alter table file
    add constraint chk_file_url_not_empty
        check (char_length(url) > 0),
    add constraint chk_file_filename_not_empty
        check (char_length(filename) > 0),
    add constraint chk_file_type
        check (type ~* '^[a-z0-9][a-z0-9!#$%&^_.+*-]*/[a-z0-9][a-z0-9!#$%&^_.+*-]*$');
