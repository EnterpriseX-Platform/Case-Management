package app

import "time"

// AgeWords lets what lists know of the case types be as old as it gets before
// anybody asks again, as after ten quiet seconds.
func (s *Service) AgeWords() {
	s.words.mu.Lock()
	defer s.words.mu.Unlock()
	for k, e := range s.words.m {
		e.at = time.Time{}
		s.words.m[k] = e
	}
}
