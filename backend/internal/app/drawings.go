package app

import (
	"context"
	"fmt"
	"strings"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
	"github.com/EnterpriseX-Platform/Case-Management/backend/pkg/bpmn"
)

// DrawingProblems are the published drawings that would not be published today:
// what reads them has become stricter since. Nothing is stopped by it. Cases go
// on running on them, up to the place that is wrong; whoever runs the server
// reads it when it starts.
func (s *Service) DrawingProblems(ctx context.Context) ([]string, error) {
	var out []string
	for _, tk := range s.TenantKeys(ctx) {
		ctx := store.WithTenant(ctx, tk)
		types, err := s.S.ListProcesses(ctx)
		if err != nil {
			return out, err
		}
		for _, t := range types {
			vs, err := s.S.ListVersions(ctx, t.Key)
			if err != nil {
				return out, err
			}
			for _, v := range vs {
				if v.Status != store.Published && v.Status != store.Deprecated {
					continue
				}
				if why := drawingFault(v.BPMN); why != "" {
					out = append(out, fmt.Sprintf("the drawing of %s, version %d (organisation %s), would not be published today: %s", t.Key, v.No, tk, why))
				}
			}
			if ctx.Err() != nil {
				return out, ctx.Err()
			}
		}
	}
	return out, nil
}

func drawingFault(xml string) string {
	ps, err := bpmn.ParseString(xml)
	if err != nil {
		return err.Error()
	}
	var all []string
	for _, f := range ps[0].Faults() {
		all = append(all, f.Node+": "+f.Why)
	}
	return strings.Join(all, "; ")
}
