package app

import (
	"context"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
)

// stepDone is what follows when somebody has done a step, in the same
// transaction: the answers are on the case, the flow has not moved on yet.
func (s *Service) stepDone(ctx context.Context, by Actor, c *store.Case, w *store.Work) error {
	if err := s.pointsBack(ctx, c, w); err != nil {
		return err
	}
	return s.keepCopy(ctx, by, c, w)
}
