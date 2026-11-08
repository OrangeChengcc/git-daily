#!/bin/sh
# Run inside the dedicated production PostgreSQL container, before migrations.
set -eu
: "${POSTGRES_DB:?}" "${POSTGRES_USER:?}" "${PG_API_PASSWORD:?}" "${PG_OWNER_PASSWORD:?}"
psql --username="$POSTGRES_USER" --dbname="$POSTGRES_DB" --no-psqlrc --set=ON_ERROR_STOP=1 <<'SQL'
\getenv api_password PG_API_PASSWORD
\getenv owner_password PG_OWNER_PASSWORD
\getenv admin_role POSTGRES_USER
SELECT 'CREATE ROLE gitdaily_owner LOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOREPLICATION'
 WHERE NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname='gitdaily_owner') \gexec
SELECT 'CREATE ROLE gitdaily_api LOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOREPLICATION'
 WHERE NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname='gitdaily_api') \gexec
ALTER ROLE gitdaily_owner PASSWORD :'owner_password';
ALTER ROLE gitdaily_api PASSWORD :'api_password';
CREATE EXTENSION IF NOT EXISTS vector WITH SCHEMA public;
CREATE EXTENSION IF NOT EXISTS pg_trgm WITH SCHEMA public;
-- Existing restored tables may belong to the bootstrap administrator.
-- Never REASSIGN OWNED on the bootstrap superuser: it also owns system objects.
SELECT format('ALTER %s %I.%I OWNER TO gitdaily_owner',
 CASE c.relkind WHEN 'S' THEN 'SEQUENCE' WHEN 'v' THEN 'VIEW' WHEN 'm' THEN 'MATERIALIZED VIEW' ELSE 'TABLE' END,
 n.nspname,c.relname)
 FROM pg_class c JOIN pg_namespace n ON n.oid=c.relnamespace
 WHERE n.nspname='public' AND c.relkind IN ('r','p','S','v','m')
 AND pg_get_userbyid(c.relowner)=:'admin_role'
 AND NOT EXISTS (SELECT 1 FROM pg_depend d WHERE d.classid='pg_class'::regclass AND d.objid=c.oid AND d.deptype='e')
 ORDER BY CASE WHEN c.relkind='S' THEN 1 ELSE 0 END \gexec
SELECT format('ALTER FUNCTION %I.%I(%s) OWNER TO gitdaily_owner',n.nspname,p.proname,pg_get_function_identity_arguments(p.oid))
 FROM pg_proc p JOIN pg_namespace n ON n.oid=p.pronamespace
 WHERE n.nspname='public' AND pg_get_userbyid(p.proowner)=:'admin_role'
 AND NOT EXISTS (SELECT 1 FROM pg_depend d WHERE d.classid='pg_proc'::regclass AND d.objid=p.oid AND d.deptype='e') \gexec
REVOKE CREATE ON SCHEMA public FROM PUBLIC;
GRANT USAGE,CREATE ON SCHEMA public TO gitdaily_owner;
GRANT USAGE ON SCHEMA public TO gitdaily_api;
GRANT SELECT,INSERT,UPDATE,DELETE ON ALL TABLES IN SCHEMA public TO gitdaily_api;
GRANT USAGE,SELECT ON ALL SEQUENCES IN SCHEMA public TO gitdaily_api;
ALTER DEFAULT PRIVILEGES FOR ROLE gitdaily_owner IN SCHEMA public
 GRANT SELECT,INSERT,UPDATE,DELETE ON TABLES TO gitdaily_api;
ALTER DEFAULT PRIVILEGES FOR ROLE gitdaily_owner IN SCHEMA public
 GRANT USAGE,SELECT ON SEQUENCES TO gitdaily_api;
SELECT 'REVOKE ALL ON public.goose_db_version FROM gitdaily_api'
 WHERE to_regclass('public.goose_db_version') IS NOT NULL \gexec
SQL
