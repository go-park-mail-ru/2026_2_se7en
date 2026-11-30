-- auth: add constraints for a new service database.

alter table profile
    add constraint fk_profile_app_user
        foreign key (user_id) references app_user (id) on delete cascade;

alter table session
    add constraint fk_session_app_user
        foreign key (user_id) references app_user (id) on delete cascade;

alter table user_contact
    add constraint fk_user_contact_owner_app_user
        foreign key (user_id) references app_user (id) on delete cascade,
    add constraint fk_user_contact_contact_app_user
        foreign key (contact_user_id) references app_user (id) on delete cascade;

alter table profile
    add constraint uq_profile_user_id unique (user_id),
    add constraint uq_profile_nickname unique (nickname);

alter table app_user
    add constraint uq_app_user_phone_number unique (phone_number);

alter table user_contact
    add constraint uq_user_contact_pair unique (user_id, contact_user_id);

alter table app_user
    add constraint chk_app_user_email_format
        check (email ~* '^[A-Za-z0-9._%+-]+@[A-Za-z0-9.-]+\.[A-Za-z]{2,}$'),
    add constraint chk_app_user_email_length
        check (char_length(email) >= 5 and char_length(email) <= 254),
    add constraint chk_app_user_password_hash_length
        check (char_length(password_hash) >= 60),
    add constraint chk_app_user_phone_format
        check (phone_number is null or phone_number ~ '^\+?[0-9]{10,15}$'),
    add constraint chk_app_user_deleted_at
        check (deleted_at is null or deleted_at >= created_at);

alter table profile
    add constraint chk_profile_nickname_format
        check (nickname ~ '^[A-Za-z0-9_]{3,32}$'),
    add constraint chk_profile_first_name_length
        check (char_length(first_name) <= 64),
    add constraint chk_profile_last_name_length
        check (last_name is null or char_length(last_name) <= 64),
    add constraint chk_profile_bio_length
        check (bio is null or char_length(bio) <= 1000);

alter table session
    add constraint chk_session_expires
        check (expires_at > created_at);

alter table user_contact
    add constraint chk_user_contact_no_self
        check (user_id <> contact_user_id),
    add constraint chk_user_contact_pseudonym_length
        check (pseudonym is null or char_length(pseudonym) <= 64);
