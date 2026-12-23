SELECT is_public, comments_enabled FROM chat LIMIT 0;
SELECT channel_read_id, channel_read_at, is_muted FROM user_in_chat LIMIT 0;
SELECT client_message_id, attachment_request FROM message LIMIT 0;
SELECT message_id FROM message_hidden_for_user LIMIT 0;
SELECT message_id, user_id FROM message_view LIMIT 0;
SELECT position, metadata FROM attachment LIMIT 0;
SELECT metadata FROM attachment_upload LIMIT 0;
SELECT emoji FROM sticker LIMIT 0;
