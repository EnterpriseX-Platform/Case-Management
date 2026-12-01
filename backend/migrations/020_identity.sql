-- Sign-in log: every attempt on the built-in sign-in (success, failure,
-- lock-out, second-factor failure) for the admin "Sign-in log" screen.
CREATE TABLE IF NOT EXISTS cm_signin (
  tenant_id text NOT NULL,
  id        bigserial,
  at        timestamptz NOT NULL,
  email     text NOT NULL DEFAULT '',
  user_id   text NOT NULL DEFAULT '',
  result    text NOT NULL,
  ip        text NOT NULL DEFAULT '',
  agent     text NOT NULL DEFAULT '',
  PRIMARY KEY (tenant_id, id)
);
CREATE INDEX IF NOT EXISTS cm_signin_at ON cm_signin (tenant_id, at DESC);
CREATE INDEX IF NOT EXISTS cm_signin_email ON cm_signin (tenant_id, lower(email));
