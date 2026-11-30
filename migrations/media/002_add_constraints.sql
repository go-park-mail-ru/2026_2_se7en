-- media: add constraints for a new service database.

alter table file
    add constraint uq_file_url unique (url);

alter table file
    add constraint chk_file_url_not_empty
        check (char_length(url) > 0),
    add constraint chk_file_filename_not_empty
        check (char_length(filename) > 0),
    add constraint chk_file_type
        check (type ~* '^[a-z0-9][a-z0-9!#$%&^_.+*-]*/[a-z0-9][a-z0-9!#$%&^_.+*-]*$');
