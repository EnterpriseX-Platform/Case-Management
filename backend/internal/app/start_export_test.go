package app

import "context"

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
