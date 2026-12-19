alter table user_in_chat
    add column if not exists is_muted boolean not null default false;

---- create above / drop below ----

alter table user_in_chat drop column if exists is_muted;
