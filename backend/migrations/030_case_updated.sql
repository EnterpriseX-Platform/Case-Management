-- Dashboards also count what was closed or paid in a period, whenever it was
-- opened: cases by the time of their last change, archived ones too. The
-- time is kept as ISO text, so its days compare as text.
CREATE INDEX IF NOT EXISTS cm_case_updated ON cm_case (tenant_id, (data->>'updatedAt'));
CREATE INDEX IF NOT EXISTS cm_case_archive_updated ON cm_case_archive (tenant_id, (data->>'updatedAt'));
