package app

// DataOutcomes and DataCodes are every word an answer about a system outside
// can carry. A test of the pages reads them here and asks for a sentence for
// each, in both languages.
var (
	DataOutcomes = []string{"ok", "done", "check", "refused", "changed", "gone", "twice", "unreachable", "slow", "busy", "paused", "broken",
		"off", "waits", "profile", "notsaved", "unknown", "rehearsed"}

	DataCodes = []string{
		// at a field
		"needed", "not-number", "too-exact", "too-small", "too-big", "too-large-number", "too-long", "not-date", "not-time", "not-choice",
		"wrong-form", "unique", "not-there", "not-allowed",
		// without one
		"still-used", "not-now", "not-yours", "too-large", "locked", "underway", "nothing",
		// for those who can put it right
		"allow", "private", "never", "name", "connect", "tls", "sign-in", "database", "no-secret", "rights", "read-only", "other-shape",
		"key-twice", "rows-ignored", "superuser", "owner", "may-write", "old", "not-open",
	}
)
