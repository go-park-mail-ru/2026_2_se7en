\set ON_ERROR_STOP on
\getenv app_password APP_DB_PASSWORD
\getenv db_name POSTGRES_DB
\set app_role :db_name '_app'
SELECT :'db_name' = 'messenger' AS is_messenger \gset
\if :is_messenger
\i /etc/se7en/postgres/message-views.sql
\endif
\i /etc/se7en/postgres/roles/common.sql
\set role_file '/etc/se7en/postgres/roles/' :db_name '.sql'
\i :role_file
