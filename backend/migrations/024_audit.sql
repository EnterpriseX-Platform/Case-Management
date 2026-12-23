-- The audit trail: found by time, person and app, and sealed as a chain.
CREATE INDEX IF NOT EXISTS cm_audit_at ON cm_audit (tenant_id, at DESC);
CREATE INDEX IF NOT EXISTS cm_audit_actor ON cm_audit (tenant_id, (data->>'actor'), seq DESC);
CREATE INDEX IF NOT EXISTS cm_audit_app ON cm_audit (tenant_id, (data->>'app'), seq DESC);

-- One row per sealed entry: hash = HMAC(key, hash of the row before + entry).
-- Entries are sealed shortly after they are committed, in the order found, so
-- writers never wait for each other. A changed, removed or slipped-in entry
-- breaks the chain.
CREATE TABLE IF NOT EXISTS cm_audit_seal (
  tenant_id text NOT NULL DEFAULT 'default',
  no        bigint NOT NULL,
  seq       bigint NOT NULL,
  at        timestamptz NOT NULL,
  key_id    text NOT NULL,
  hash      text NOT NULL,
  PRIMARY KEY (tenant_id, no),
  UNIQUE (tenant_id, seq)
);
SELECT cm_tenant_policy('cm_audit_seal');

CREATE OR REPLACE FUNCTION cm_grant_app() RETURNS void LANGUAGE plpgsql AS $$
DECLARE t regclass;
BEGIN
  IF NOT EXISTS (SELECT FROM pg_roles WHERE rolname = 'cm_app') THEN RETURN; END IF;
  EXECUTE format('GRANT USAGE ON SCHEMA %I TO cm_app', current_schema());
  FOR t IN SELECT c.oid::regclass FROM pg_class c WHERE c.relkind = 'r' AND c.relname LIKE 'cm\_%' AND c.relnamespace = current_schema()::regnamespace LOOP
    EXECUTE format('GRANT SELECT, INSERT, UPDATE, DELETE ON %s TO cm_app', t);
  END LOOP;
  REVOKE UPDATE, DELETE ON cm_audit, cm_audit_seal FROM cm_app;
  REVOKE INSERT, UPDATE, DELETE ON cm_migration FROM cm_app;
  EXECUTE format('GRANT USAGE, SELECT ON ALL SEQUENCES IN SCHEMA %I TO cm_app', current_schema());
EXCEPTION WHEN insufficient_privilege THEN RAISE NOTICE 'cm_app: rights not granted';
END $$;
SELECT cm_grant_app();
