package app

// What the store keeps of a case, its work and its version names the case type
// and the app by their keys. An answer has their ids beside them.

import (
	"context"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
)

type ShownCase struct {
	*store.Case
	ProcessID string `json:"processId,omitempty"`
	AppID     string `json:"appId,omitempty"`
}

type ShownWork struct {
	*store.Work
	ProcessID string `json:"processId,omitempty"`
	AppID     string `json:"appId,omitempty"`
}

type ShownVersion struct {
	*store.Version
	ProcessID string `json:"processId,omitempty"`
}

// WithIDs adds these ids to an answer: to a case, work or version, to lists of
// them, and to those that are parts of an answer put together by hand. Anything
// else comes back as it is.
func (s *Service) WithIDs(ctx context.Context, v any) any {
	switch x := v.(type) {
	case *store.Case:
		if x == nil {
			return v
		}
		return s.withCaseIDs(ctx, []*store.Case{x})[0]
	case []*store.Case:
		if x == nil {
			return v
		}
		return s.withCaseIDs(ctx, x)
	case *store.Work:
		if x == nil {
			return v
		}
		return s.withWorkIDs(ctx, []*store.Work{x})[0]
	case []*store.Work:
		if x == nil {
			return v
		}
		return s.withWorkIDs(ctx, x)
	case *store.Version:
		if x == nil {
			return v
		}
		return s.withVersionIDs(ctx, []*store.Version{x})[0]
	case []*store.Version:
		if x == nil {
			return v
		}
		return s.withVersionIDs(ctx, x)
	case map[string]any:
		if x == nil {
			return v
		}
		out := make(map[string]any, len(x))
		for k, part := range x {
			switch part.(type) {
			case map[string]any: // data of a case or a form, not an answer
				out[k] = part
			default:
				out[k] = s.WithIDs(ctx, part)
			}
		}
		return out
	}
	return v
}

func (s *Service) withCaseIDs(ctx context.Context, cs []*store.Case) []ShownCase {
	ps, as := s.idsOf(ctx, store.KindProcess), s.idsOf(ctx, store.KindApp)
	out := make([]ShownCase, len(cs))
	for i, c := range cs {
		out[i] = ShownCase{Case: c, ProcessID: ps.id[c.ProcessKey], AppID: as.id[c.App]}
	}
	return out
}

func (s *Service) withWorkIDs(ctx context.Context, ws []*store.Work) []ShownWork {
	as, types := s.idsOf(ctx, store.KindApp), s.typeIDs(ctx, ws)
	out := make([]ShownWork, len(ws))
	for i, w := range ws {
		out[i] = ShownWork{Work: w, ProcessID: types[w.CaseID], AppID: as.id[w.App]}
	}
	return out
}

func (s *Service) withVersionIDs(ctx context.Context, vs []*store.Version) []ShownVersion {
	ps := s.idsOf(ctx, store.KindProcess)
	out := make([]ShownVersion, len(vs))
	for i, v := range vs {
		out[i] = ShownVersion{Version: v, ProcessID: ps.id[v.ProcessKey]}
	}
	return out
}

// typeIDs are the ids of the case types of work, by case.
func (s *Service) typeIDs(ctx context.Context, ws []*store.Work) map[string]string {
	out := map[string]string{}
	cs, err := s.casesOf(ctx, ws, nil)
	if err != nil { // the work is worth showing without
		return out
	}
	ps := s.idsOf(ctx, store.KindProcess)
	for _, w := range ws {
		c := cs[w.CaseID]
		if c == nil && w.Test && out[w.CaseID] == "" { // trials are in no list
			c, _ = s.S.GetCase(ctx, w.CaseID)
		}
		if c != nil {
			out[w.CaseID] = ps.id[c.ProcessKey]
		}
	}
	return out
}
