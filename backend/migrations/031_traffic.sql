-- Computer traffic data: who used the service, from which address, when. The
-- law asks to keep it for at least 90 days and in a form nobody can change.
-- One row holds what was written together (some seconds of use); its hash
-- covers the hash of the row before it.
CREATE TABLE IF NOT EXISTS cm_traffic (
  tenant_id text NOT NULL DEFAULT 'default',
  no        bigint NOT NULL,
  from_at   timestamptz NOT NULL,
  to_at     timestamptz NOT NULL,
  key_id    text NOT NULL,
  prev      text NOT NULL,
  hash      text NOT NULL,
  data      text NOT NULL,
  PRIMARY KEY (tenant_id, no)
);
CREATE INDEX IF NOT EXISTS cm_traffic_at ON cm_traffic (tenant_id, to_at);
SELECT cm_tenant_policy('cm_traffic');

-- The only way to take rows out: from the oldest on, up to the first one that
-- has to stay (so that no hole appears), and none younger than 90 days,
-- whoever asks.
CREATE OR REPLACE FUNCTION cm_traffic_drop(tenant text, before timestamptz) RETURNS bigint
LANGUAGE sql SECURITY DEFINER AS $$
  WITH stays AS (SELECT least(max(no), min(no) FILTER (WHERE to_at >= least(before, now() - interval '90 days'))) AS no
    FROM cm_traffic WHERE tenant_id = tenant),
  gone AS (DELETE FROM cm_traffic WHERE tenant_id = tenant AND no < (SELECT no FROM stays) RETURNING 1)
  SELECT count(*) FROM gone;
$$;
DO $$ BEGIN
  EXECUTE format('ALTER FUNCTION cm_traffic_drop(text, timestamptz) SET search_path = %I, pg_temp', current_schema());
END $$;

CREATE OR REPLACE FUNCTION cm_grant_app() RETURNS void LANGUAGE plpgsql AS $$
DECLARE t regclass;
BEGIN
  IF NOT EXISTS (SELECT FROM pg_roles WHERE rolname = 'cm_app') THEN RETURN; END IF;
  EXECUTE format('GRANT USAGE ON SCHEMA %I TO cm_app', current_schema());
  FOR t IN SELECT c.oid::regclass FROM pg_class c WHERE c.relkind = 'r' AND c.relname LIKE 'cm\_%' AND c.relnamespace = current_schema()::regnamespace LOOP
    EXECUTE format('GRANT SELECT, INSERT, UPDATE, DELETE ON %s TO cm_app', t);
  END LOOP;
  REVOKE UPDATE, DELETE ON cm_audit, cm_audit_seal, cm_traffic FROM cm_app;
  REVOKE INSERT, UPDATE, DELETE ON cm_migration FROM cm_app;
  EXECUTE format('GRANT USAGE, SELECT ON ALL SEQUENCES IN SCHEMA %I TO cm_app', current_schema());
EXCEPTION WHEN insufficient_privilege THEN RAISE NOTICE 'cm_app: rights not granted';
END $$;
SELECT cm_grant_app();
