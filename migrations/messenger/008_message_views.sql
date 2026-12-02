-- Store one view per authenticated user and channel post.
-- User IDs belong to the separate auth database, so only message_id has a foreign key.
create table if not exists message_view (
    message_id uuid not null references message (id) on delete cascade,
    user_id uuid not null,
    viewed_at timestamptz not null default now(),
    primary key (message_id, user_id)
);

create index if not exists idx_message_view_user_id on message_view (user_id);

-- The messenger service queries and inserts view rows.
grant select, insert on message_view to messenger;

---- create above / drop below ----

drop table if exists message_view;
