package app

import (
	"context"
	"fmt"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
)

// What was handed in stays as it was while others decide on it: whoever opened
// a case changes and deletes its files only while it is their turn, for
// example after it was sent back. Whoever manages the case still may.

// handedIn reports whether a case is out of the hands of the person who opened it.
func (s *Service) handedIn(ctx context.Context, by Actor, c *store.Case, acc CaseAccess) (bool, error) {
	if c.OpenedBy() != by.ID || acc.Can("manage") {
		return false, nil
	}
	ws, err := s.S.ListWork(ctx, store.WorkFilter{CaseID: c.ID})
	if err != nil {
		return false, err
	}
	ws = steps(ws)
	return len(ws) > 0 && len(s.WorkableBy(ctx, by, ws)) == 0, nil
}

// inTheirHands refuses a change to a file that was handed in.
func (s *Service) inTheirHands(ctx context.Context, by Actor, c *store.Case, acc CaseAccess) error {
	shut, err := s.handedIn(ctx, by, c, acc)
	if err == nil && shut {
		err = fmt.Errorf("%w: the request is with somebody else now: its files can be changed when it is sent back", ErrForbidden)
	}
	return err
}

// FileRight is what one person may do with one file of a case.
type FileRight struct {
	Version bool `json:"version,omitempty"`
	Delete  bool `json:"delete,omitempty"`
	Class   bool `json:"class,omitempty"`
}

// FileRights tells for the list of files which of them the person may replace,
// delete or class, by the rules the changes themselves are held to.
func (s *Service) FileRights(ctx context.Context, by Actor, caseID string, fs []*store.FileMeta) (map[string]FileRight, error) {
	c, err := s.viewCase(ctx, by, caseID)
	if err != nil {
		return nil, err
	}
	acc := s.Access(ctx, by, c)
	shut, err := s.handedIn(ctx, by, c, acc)
	if err != nil {
		return nil, err
	}
	out := map[string]FileRight{}
	for _, f := range fs {
		if f.Deleted {
			continue
		}
		own, manage := f.UploadedBy == by.ID, acc.Can("manage")
		out[f.ID] = FileRight{Version: !shut && (own || acc.Can("work") || manage), Delete: !shut && (own || manage) && needRight(acc, RightDelete) == nil, Class: own || manage}
	}
	return out, nil
}
