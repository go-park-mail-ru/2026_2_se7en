create table if not exists message_hidden_for_user (
    message_id uuid not null references message(id) on delete cascade,
    user_id uuid not null references app_user(id) on delete cascade,
    created_at timestamptz not null default now(),
    updated_at timestamptz not null default now(),
    primary key (message_id, user_id)
);

create index if not exists idx_message_hidden_for_user_user_id
    on message_hidden_for_user (user_id, message_id);

---- create above / drop below ----

drop table if exists message_hidden_for_user;
