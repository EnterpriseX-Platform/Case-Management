-- Attachments and the full-text case index.
CREATE EXTENSION IF NOT EXISTS pg_trgm;

CREATE TABLE IF NOT EXISTS cm_file (
  tenant_id   text NOT NULL,
  id          text NOT NULL,
  case_id     text,
  uploaded_at timestamptz NOT NULL,
  deleted     boolean NOT NULL DEFAULT false,
  data        jsonb NOT NULL,
  text        text,          -- extracted text, for search
  content     bytea,         -- database driver only
  PRIMARY KEY (tenant_id, id)
);
CREATE INDEX IF NOT EXISTS cm_file_case ON cm_file (tenant_id, case_id);

-- One row per case: number, title, data values, remarks and file text.
-- Trigram index: substring (ILIKE) matches work for text without spaces.
CREATE TABLE IF NOT EXISTS cm_search (
  tenant_id   text NOT NULL,
  case_id     text NOT NULL,
  process_key text NOT NULL,
  status      text NOT NULL,
  created_at  timestamptz NOT NULL,
  updated_at  timestamptz NOT NULL,
  revision    int NOT NULL,
  body        text NOT NULL,
  PRIMARY KEY (tenant_id, case_id)
);
CREATE INDEX IF NOT EXISTS cm_search_body ON cm_search USING gin (body gin_trgm_ops);
CREATE INDEX IF NOT EXISTS cm_search_filter ON cm_search (tenant_id, process_key, status, created_at);
