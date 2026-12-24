package app

import "time"

// SetQueueTurn is for tests; what it returns puts it back.
func SetQueueTurn(d time.Duration) func() {
	was := queueTurn
	queueTurn = d
	return func() { queueTurn = was }
}

// SetCasePage is for tests; what it returns puts it back.
func SetCasePage(n int) func() {
	was := casePage
	casePage = n
	return func() { casePage = was }
}
