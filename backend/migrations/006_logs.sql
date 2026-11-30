-- Event log for Explore, dashboards and alert rules: one row per line,
-- labels indexed for selectors, the line kept as text (usually JSON).
CREATE TABLE IF NOT EXISTS cm_log (
  tenant_id text NOT NULL,
  seq       bigserial,
  at        timestamptz NOT NULL,
  labels    jsonb NOT NULL,
  line      text NOT NULL,
  PRIMARY KEY (tenant_id, seq)
);
CREATE INDEX IF NOT EXISTS cm_log_at ON cm_log (tenant_id, at DESC);
CREATE INDEX IF NOT EXISTS cm_log_labels ON cm_log USING gin (labels jsonb_path_ops);
