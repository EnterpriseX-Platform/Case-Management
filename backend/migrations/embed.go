// Package migrations embeds the SQL schema, applied in order at start.
package migrations

import _ "embed"

//go:embed 001_init.sql
var Init string

//go:embed 002_ops.sql
var Ops string

//go:embed 003_work.sql
var Work string

//go:embed 004_services.sql
var Services string

//go:embed 005_scale.sql
var Scale string

//go:embed 006_logs.sql
var Logs string

//go:embed 010_files_search.sql
var FilesSearch string

//go:embed 020_identity.sql
var Identity string

//go:embed 021_tenant_isolation.sql
var TenantIsolation string

//go:embed 022_apps.sql
var Apps string

//go:embed 023_news.sql
var News string

//go:embed 024_audit.sql
var Audit string

//go:embed 025_files.sql
var Files string

//go:embed 030_case_updated.sql
var CaseUpdated string

//go:embed 031_traffic.sql
var Traffic string

//go:embed 032_notice_settled.sql
var NoticeSettled string

//go:embed 033_ids.sql
var Ids string

//go:embed 034_load.sql
var Load string

//go:embed 035_source_calls.sql
var SourceCalls string

// All returns the migrations in order; new ones go at the end (they are
// recorded by position). Every script is idempotent.
func All() []string {
	return []string{Init, Ops, Work, Services, Scale, Logs, FilesSearch, Identity, TenantIsolation, Apps, News, Audit, Files, CaseUpdated, Traffic, NoticeSettled, Ids, Load, SourceCalls}
}
