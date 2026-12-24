package app

import (
	"cmp"
	"context"
	"slices"
	"time"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
)

// LiveApp says which release of an app people use. Releases of apps are data
// of an organisation, not programs: they go back on the page of the app.
type LiveApp struct {
	Tenant  string     `json:"tenant"`
	App     string     `json:"app"`
	Name    store.Text `json:"name"`
	Status  string     `json:"status"` // live | paused
	Release int        `json:"release"`
	Last    int        `json:"last"` // highest number: more than release = somebody went back, or one waits
	Note    string     `json:"note,omitempty"`
	Since   *time.Time `json:"since,omitempty"`
	By      string     `json:"by,omitempty"` // name of who put it to use
	Back    bool       `json:"back,omitempty"`
	Path    string     `json:"path"` // page where it can go back
}

type LiveApps struct {
	Tenants []*store.TenantDef `json:"tenants"`
	Items   []LiveApp          `json:"items"`
}

// LiveApps lists them for every active organisation. The content of the apps
// is not told.
func (s *Service) LiveApps(ctx context.Context, by Actor) (*LiveApps, error) {
	if err := s.mayRun(ctx, by); err != nil {
		return nil, err
	}
	out := &LiveApps{Tenants: []*store.TenantDef{{Key: s.HomeTenant(), Name: s.Theme(ctx).Product, Active: true}}, Items: []LiveApp{}}
	if ts, ok := s.tenantStore(); ok {
		list, err := ts.ListTenantDefs(ctx)
		if err != nil {
			return nil, err
		}
		for _, t := range list {
			if t.Active && t.Key != s.HomeTenant() {
				out.Tenants = append(out.Tenants, &store.TenantDef{Key: t.Key, Name: t.Name, Active: true})
			}
		}
	}
	for _, t := range out.Tenants {
		ctx := store.WithTenant(ctx, t.Key)
		as, err := s.S.ListApps(ctx)
		if err != nil {
			return nil, err
		}
		for _, a := range as {
			if a.Live == 0 {
				continue
			}
			r, err := s.S.GetAppRelease(ctx, a.Key, a.Live)
			if err != nil {
				return nil, err
			}
			x := LiveApp{Tenant: t.Key, App: a.Key, Name: r.Content.Name, Status: a.Status, Release: a.Live, Last: a.Last, Note: r.Note, Since: r.DecidedAt, By: r.DecidedBy, Path: "/" + t.Key + "/designer/apps/" + firstNonEmpty(a.ID, a.Key)}
			// gone back to: only the trail knows when and by whom
			if at, ok := s.S.(store.AuditTrail); ok {
				es, err := at.SearchAudit(ctx, store.AuditQuery{Entity: "app", Ref: a.Key, Action: "app.back", Limit: 1})
				if err != nil {
					return nil, err
				}
				if len(es) > 0 && (x.Since == nil || es[0].At.After(*x.Since)) && atoi(es[0].Data["release"]) == a.Live {
					x.Since, x.By, x.Back = &es[0].At, es[0].Actor, true
				}
			}
			if u, err := s.S.GetUser(ctx, x.By); err == nil {
				x.By = firstNonEmpty(u.Name, x.By)
			}
			out.Items = append(out.Items, x)
		}
	}
	slices.SortStableFunc(out.Items, func(a, b LiveApp) int { return cmp.Or(cmp.Compare(a.Tenant, b.Tenant), cmp.Compare(a.App, b.App)) })
	return out, nil
}

// atoi reads a number of the trail: an int in memory, a float64 out of JSON.
func atoi(v any) int {
	switch n := v.(type) {
	case int:
		return n
	case float64:
		return int(n)
	}
	return 0
}
