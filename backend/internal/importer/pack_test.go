package importer_test

import (
	"context"
	"os"
	"testing"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/app"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/importer"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
)

// The dashboards and pages of the sample pack can be opened, changed and
// saved after it was imported, also over an earlier import.
func TestPackDashboardsCanBeSaved(t *testing.T) {
	data, err := os.ReadFile("../../../packs/dbis.cmpack")
	if err != nil {
		t.Skip(err)
	}
	s, ctx := app.New(store.NewMemory(), nil, []byte("x")), context.Background()
	by := app.Actor{ID: "adm", Roles: []string{app.RoleAdmin, app.RoleDesigner, app.RoleApprover}}
	for range 2 {
		b, err := importer.Parse("dbis.cmpack", data, importer.Options{})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := importer.Commit(ctx, s, by, b, "dbis.cmpack"); err != nil {
			t.Fatal(err)
		}
	}
	ds, err := s.Dashboards(ctx, by)
	if err != nil || len(ds) == 0 {
		t.Fatalf("no dashboards: %v", err)
	}
	for _, d := range ds {
		for _, w := range d.Widgets {
			if _, err := s.Query(ctx, by, w, app.DashFilter{Days: 365, Where: d.Where, Process: d.Process}); err != nil {
				t.Errorf("%s, %s: %v", d.Name, w.Title, err)
			}
		}
		n := *d
		n.ID, n.Rev = "", 0 // as somebody would who makes it anew
		if _, err := s.SaveDashboard(ctx, by, &n); err != nil {
			t.Errorf("%s: %v", d.Name, err)
		}
		if _, err := s.SaveDashboard(ctx, by, d); err != nil {
			t.Errorf("%s: %v", d.Name, err)
		}
	}
	ps, _ := s.S.ListScreens(ctx)
	for _, p := range ps {
		if _, err := s.SaveScreen(ctx, by, *p); err != nil {
			t.Errorf("%s: %v", p.Name, err)
		}
	}
}
