-- Tenant separation enforced by the database as well as by every query.
--
-- 1. Records of the platform itself (the tenant list, and the sign-in service
--    when it serves every organisation) were written under the home tenant;
--    they belong to "_platform".
-- 2. Row-level security: a connection sees only the rows of the tenant in its
--    cm.tenant setting ("*" = all, used by migrations).
-- 3. The application works as the role cm_app (see Postgres.restrict), which
--    owns nothing, cannot bypass the policies even when the login account is a
--    superuser, and cannot change or delete audit entries. Where the login
--    account may not create roles, it stays the table owner: the policies
--    still apply (FORCE), only the audit protection is missing.
-- A database dump needs a superuser or BYPASSRLS account.

INSERT INTO cm_doc (tenant_id, kind, key, data)
  SELECT DISTINCT ON (key) '_platform', kind, key, data FROM cm_doc
   WHERE kind = 'tenant' AND tenant_id <> '_platform' ORDER BY key
  ON CONFLICT DO NOTHING;
DELETE FROM cm_doc WHERE kind = 'tenant' AND tenant_id <> '_platform';

-- Sign-in requests and codes live for minutes and nothing removed them, so a
-- system that ran for weeks holds hundreds of thousands. The ended ones go;
-- the system now removes them itself (PruneSignIns).
DELETE FROM cm_doc WHERE kind IN ('idp.req', 'idp.code')
   AND CASE WHEN jsonb_typeof(data->'exp') = 'number' THEN (data->>'exp')::numeric < extract(epoch FROM now()) ELSE false END;

-- copied, not moved: a per-organisation sign-in service keeps reading its own
INSERT INTO cm_doc (tenant_id, kind, key, data)
  SELECT DISTINCT ON (kind, key) '_platform', kind, key, data FROM cm_doc
   WHERE kind LIKE 'idp.%' AND tenant_id <> '_platform' ORDER BY kind, key
  ON CONFLICT DO NOTHING;

-- cm_tenant_policy secures one table; later migrations call it for new tables.
CREATE OR REPLACE FUNCTION cm_tenant_policy(t regclass) RETURNS void LANGUAGE plpgsql AS $$
BEGIN
  EXECUTE format('ALTER TABLE %s ENABLE ROW LEVEL SECURITY', t);
  EXECUTE format('ALTER TABLE %s FORCE ROW LEVEL SECURITY', t);
  EXECUTE format('DROP POLICY IF EXISTS cm_tenant ON %s', t);
  EXECUTE format('CREATE POLICY cm_tenant ON %s USING (tenant_id = current_setting(''cm.tenant'', true) OR current_setting(''cm.tenant'', true) = ''*'')', t);
END $$;

SELECT cm_tenant_policy(c.oid::regclass)
  FROM pg_class c JOIN pg_attribute a ON a.attrelid = c.oid AND a.attname = 'tenant_id' AND NOT a.attisdropped
 WHERE c.relkind = 'r' AND c.relname LIKE 'cm\_%' AND c.relnamespace = current_schema()::regnamespace;

DO $$
BEGIN
  IF NOT EXISTS (SELECT FROM pg_roles WHERE rolname = 'cm_app') THEN
    BEGIN
      CREATE ROLE cm_app NOLOGIN;
    EXCEPTION
      WHEN insufficient_privilege THEN RAISE NOTICE 'cm_app not created: no right to create roles';
      WHEN duplicate_object OR unique_violation THEN NULL; -- another database of the cluster was faster
    END;
  END IF;
  -- from PostgreSQL 16 the creator of a role may not work as it until granted
  IF NOT (SELECT rolsuper FROM pg_roles WHERE rolname = current_user) THEN
    BEGIN
      GRANT cm_app TO CURRENT_USER;
    EXCEPTION
      WHEN insufficient_privilege OR undefined_object THEN RAISE NOTICE 'cm_app: this account may not work as it';
      WHEN unique_violation THEN NULL; -- another database of the cluster was faster
    END;
  END IF;
END $$;

-- cm_grant_app gives cm_app its rights on every table; later migrations that
-- add tables call it again.
CREATE OR REPLACE FUNCTION cm_grant_app() RETURNS void LANGUAGE plpgsql AS $$
DECLARE t regclass;
BEGIN
  IF NOT EXISTS (SELECT FROM pg_roles WHERE rolname = 'cm_app') THEN RETURN; END IF;
  EXECUTE format('GRANT USAGE ON SCHEMA %I TO cm_app', current_schema());
  FOR t IN SELECT c.oid::regclass FROM pg_class c WHERE c.relkind = 'r' AND c.relname LIKE 'cm\_%' AND c.relnamespace = current_schema()::regnamespace LOOP
    EXECUTE format('GRANT SELECT, INSERT, UPDATE, DELETE ON %s TO cm_app', t);
  END LOOP;
  REVOKE UPDATE, DELETE ON cm_audit FROM cm_app;
  REVOKE INSERT, UPDATE, DELETE ON cm_migration FROM cm_app;
  EXECUTE format('GRANT USAGE, SELECT ON ALL SEQUENCES IN SCHEMA %I TO cm_app', current_schema());
EXCEPTION WHEN insufficient_privilege THEN RAISE NOTICE 'cm_app: rights not granted';
END $$;
SELECT cm_grant_app();
