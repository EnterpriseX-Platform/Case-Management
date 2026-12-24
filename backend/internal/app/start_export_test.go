package app

import (
	"context"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
)

// ForgetApps lets a test change an app behind the back of the service.
func (s *Service) ForgetApps() { s.flushApps(context.Background()) }

// ForgetAnswers makes the next comparison read the answers again.
func ForgetAnswers(s *Service) {
	s.answersOf.mu.Lock()
	s.answersOf.m = nil
	s.answersOf.mu.Unlock()
}

// CountAlike compares one text with many, as the list under a field does.
func CountAlike(texts []string, text string, percent int) int {
	n, q := 0, trigrams(plainRunes(text))
	for _, x := range texts {
		if alike(q, trigrams(plainRunes(x))) >= percent {
			n++
		}
	}
	return n
}

// CaseReportForTest is the document of a case before it becomes a file.
func CaseReportForTest(s *Service, ctx context.Context, by Actor, caseID string, t *store.ReportTemplate) *ReportDoc {
	c, err := s.S.GetCase(ctx, caseID)
	if err != nil {
		panic(err)
	}
	of, err := s.reportCase(ctx, by, c, t.Lang)
	if err != nil {
		panic(err)
	}
	d, err := s.runReportDoc(ctx, by, t, nil, of)
	if err != nil {
		panic(err)
	}
	return d
}

func StripForTest(gs []store.HeadGroup, stages []store.Stage, c *store.Case) []string {
	var out []string
	for _, x := range stripOf(gs, stages, c) {
		out = append(out, x.State)
	}
	return out
}
