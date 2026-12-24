package app

import (
	"context"
	"time"
)

// MailBytes shows tests what is sent.
func MailBytes(m Mail) ([]byte, error) { return m.bytes(time.Now()) }

// SetMailPatience makes a mail server that says nothing a matter of
// milliseconds; call what comes back to undo it.
func SetMailPatience(d time.Duration) func() {
	was := mailPatience
	mailPatience = d
	return func() { mailPatience = was }
}

// CheckAppContent and PartLook are the checks of a draft and the look of a
// page of one case type.
var (
	CheckAppContent = cleanContent
	PartLook        = partLook
)

// WebLetters are the letters of a case as who sent it in reads them.
func (s *Service) WebLetters(ctx context.Context, caseID string) ([]*Issued, error) {
	return s.webLetters(ctx, "", caseID)
}
