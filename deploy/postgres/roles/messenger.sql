GRANT SELECT ON chat_role TO messenger_app;
GRANT SELECT, INSERT, UPDATE ON chat, user_in_chat, message TO messenger_app;
REVOKE SELECT ON message_edit FROM messenger_app;
GRANT INSERT ON message_edit TO messenger_app;
GRANT SELECT, INSERT ON message_hidden_for_user, message_view TO messenger_app;
