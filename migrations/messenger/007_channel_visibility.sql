alter table chat add column if not exists is_public boolean not null default false;

---- create above / drop below ----

alter table chat drop column if exists is_public;
