alter table attachment_file drop constraint attachment_file_kind_check;
alter table attachment_file add constraint attachment_file_kind_check
    check (kind in ('image', 'video', 'document', 'voice'));
