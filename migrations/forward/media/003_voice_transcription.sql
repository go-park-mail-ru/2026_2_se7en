alter table attachment_file add column if not exists transcript text,
    add column if not exists transcription_error text not null default '';
