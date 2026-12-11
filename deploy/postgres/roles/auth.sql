REVOKE DELETE ON app_user FROM auth_app;
GRANT SELECT, INSERT, UPDATE ON app_user TO auth_app;
GRANT SELECT, INSERT, UPDATE ON profile TO auth_app;
GRANT SELECT, INSERT, UPDATE, DELETE ON session TO auth_app;
GRANT SELECT, INSERT, DELETE ON user_contact TO auth_app;
