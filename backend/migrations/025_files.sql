-- files waiting for the virus check
CREATE INDEX IF NOT EXISTS cm_file_scan ON cm_file (tenant_id, uploaded_at) WHERE data->>'scan' = 'pending';
