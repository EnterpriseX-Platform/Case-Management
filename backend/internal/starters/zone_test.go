package starters_test

import "time"

// The tests run in the time of the office, as the server does (cmd/server),
// also on a build machine that is in UTC.
func init() { time.Local = time.FixedZone("+07", 7*3600) }
