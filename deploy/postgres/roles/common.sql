\set ON_ERROR_STOP on
SELECT format('CREATE ROLE %I LOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOINHERIT NOREPLICATION NOBYPASSRLS', :'app_role')
WHERE NOT EXISTS (SELECT FROM pg_roles WHERE rolname = :'app_role') \gexec
ALTER ROLE :"app_role" WITH LOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOINHERIT NOREPLICATION NOBYPASSRLS;
SET log_min_duration_statement = -1;
ALTER ROLE :"app_role" PASSWORD :'app_password';
RESET log_min_duration_statement;
REVOKE ALL ON DATABASE :"db_name" FROM PUBLIC;
GRANT CONNECT ON DATABASE :"db_name" TO :"app_role";
REVOKE CREATE ON SCHEMA public FROM PUBLIC;
GRANT USAGE ON SCHEMA public TO :"app_role";
ALTER ROLE :"app_role" IN DATABASE :"db_name" SET statement_timeout = '1s';
ALTER ROLE :"app_role" IN DATABASE :"db_name" SET lock_timeout = '250ms';
ALTER ROLE :"app_role" IN DATABASE :"db_name" SET idle_in_transaction_session_timeout = '5s';
CREATE EXTENSION IF NOT EXISTS pg_stat_statements;
