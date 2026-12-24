// Package keep holds the connections of each connect.Link.Pool as long as they
// are used.
package keep

import (
	"strings"
	"sync"
	"time"
)

// Most is how many pools one process keeps.
const Most = 50

// Set keeps one T for each name. End closes one that nobody gets any more; it
// may still be in use and must not wait.
type Set[T any] struct {
	End func(T)

	mu  sync.Mutex
	all map[string]*kept[T]
}

type kept[T any] struct {
	it   T
	used time.Time
}

// Get gives the one with this name, or makes it. One that is too many takes
// the place of the one used longest ago.
func (s *Set[T]) Get(name string, make func() (T, error)) (T, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if k := s.all[name]; k != nil {
		k.used = time.Now()
		return k.it, nil
	}
	it, err := make()
	if err != nil {
		return it, err
	}
	if len(s.all) >= Most {
		oldest := ""
		for n, k := range s.all {
			if oldest == "" || k.used.Before(s.all[oldest].used) {
				oldest = n
			}
		}
		s.End(s.all[oldest].it)
		delete(s.all, oldest)
	}
	if s.all == nil {
		s.all = map[string]*kept[T]{}
	}
	s.all[name] = &kept[T]{it: it, used: time.Now()}
	return it, nil
}

// Drop ends all whose name begins with prefix.
func (s *Set[T]) Drop(prefix string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for n, k := range s.all {
		if strings.HasPrefix(n, prefix) {
			s.End(k.it)
			delete(s.all, n)
		}
	}
}
