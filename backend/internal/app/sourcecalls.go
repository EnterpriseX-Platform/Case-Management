package app

import "context"

// RunSourceCalls follows up writes to other systems whose end is not known. It
// returns how many lines it moved to another state.
func (s *Service) RunSourceCalls(ctx context.Context) (int, error) { return 0, nil }

// RunSourceCallRetention removes the lines of writes that ended long ago.
func (s *Service) RunSourceCallRetention(ctx context.Context) (int, error) { return 0, nil }
