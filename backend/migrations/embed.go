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

// All returns the migrations in order. Every script is idempotent.
func All() []string { return []string{Init, Ops, Work, Services, Scale, Logs, FilesSearch, Identity} }
