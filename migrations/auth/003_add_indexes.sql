-- auth: add indexes for a new service database.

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
