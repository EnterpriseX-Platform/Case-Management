-- who read an announcement, and what a person read
CREATE INDEX IF NOT EXISTS cm_newsread_news ON cm_doc (tenant_id, (data->>'news')) WHERE kind = 'newsread';
CREATE INDEX IF NOT EXISTS cm_newsread_user ON cm_doc (tenant_id, (data->>'user')) WHERE kind = 'newsread';
