-- Writes to systems outside: what was asked, and what became of it.
-- No value anybody typed stands here.
CREATE TABLE IF NOT EXISTS cm_source_call (
  tenant_id  text        NOT NULL DEFAULT 'default',
  id         text        NOT NULL,               -- the request, named by the page
  at         timestamptz NOT NULL,
  app        text        NOT NULL,
  rel        integer     NOT NULL,               -- release it was asked in
  op         text        NOT NULL,               -- "loans.change"
  does       text        NOT NULL,               -- add | change | remove
  source     text        NOT NULL,
  person     text        NOT NULL,
  same       text        NOT NULL,               -- HMAC of app, operation, row and values
  state      text        NOT NULL CHECK (state IN
             ('asked','sent','done','refused','changed','failed','unknown')),
  code       text        NOT NULL DEFAULT '',    -- why, from section 11
  proof      jsonb,                              -- PostgreSQL: number of the transaction, start of the server
  ref        text        NOT NULL DEFAULT '',    -- reference in the log of the server
  ended_at   timestamptz,
  look_at    timestamptz,                        -- unknown: when the server asks again; none = never
  settled_by text        NOT NULL DEFAULT '',    -- a person who looked and said so
  settled_as text        NOT NULL DEFAULT '' CHECK (settled_as IN ('','saved','not saved')),
  PRIMARY KEY (tenant_id, id)
);
CREATE INDEX IF NOT EXISTS cm_source_call_open ON cm_source_call (tenant_id, at)
  WHERE state IN ('asked','sent','unknown') AND settled_as = '';
CREATE INDEX IF NOT EXISTS cm_source_call_same ON cm_source_call (tenant_id, person, op, same, at);
CREATE INDEX IF NOT EXISTS cm_source_call_at ON cm_source_call (tenant_id, at);
SELECT cm_tenant_policy('cm_source_call');
SELECT cm_grant_app();
