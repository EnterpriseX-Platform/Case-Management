-- Apps: cases and work know the app they belong to (data->>'app').
CREATE INDEX IF NOT EXISTS cm_case_app ON cm_case (tenant_id, (data->>'app'), created_at DESC) WHERE data->>'app' IS NOT NULL;
CREATE INDEX IF NOT EXISTS cm_work_app ON cm_work (tenant_id, (data->>'app'), status) WHERE data->>'app' IS NOT NULL;
CREATE INDEX IF NOT EXISTS cm_apprel_app ON cm_doc (tenant_id, (data->>'app')) WHERE kind = 'apprel';
