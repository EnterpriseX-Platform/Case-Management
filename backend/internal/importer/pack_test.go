package importer_test

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"os"
	"reflect"
	"strings"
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
	var ids any
	for range 2 {
		b, err := importer.Parse("dbis.cmpack", data, importer.Options{})
		if err != nil {
			t.Fatal(err)
		}
		job, err := importer.Commit(ctx, s, by, b, "dbis.cmpack")
		if err != nil {
			t.Fatal(err)
		}
		if ids != nil && !reflect.DeepEqual(ids, job.Summary["ids"]) {
			t.Fatalf("other ids the second time: %v, were %v", job.Summary["ids"], ids)
		}
		ids = job.Summary["ids"]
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
		if x, err := s.SaveDashboard(ctx, by, &n); err != nil {
			t.Errorf("%s: %v", d.Name, err)
		} else if x.UID != x.ID || x.UID == d.UID { // it is named by its id, not by the one it was copied from
			t.Errorf("%s: made anew with %q, %q", d.Name, x.ID, x.UID)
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

// What stops publishing now does not stop the sample pack: a copy of every
// version can be handed in as it came.
func TestPackCanBePublishedAgain(t *testing.T) {
	data, err := os.ReadFile("../../../packs/dbis.cmpack")
	if err != nil {
		t.Skip(err)
	}
	s, ctx := app.New(store.NewMemory(), nil, []byte("x")), context.Background()
	by := app.Actor{ID: "adm", Roles: []string{app.RoleAdmin, app.RoleDesigner, app.RoleApprover}}
	b, err := importer.Parse("dbis.cmpack", data, importer.Options{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := importer.Commit(ctx, s, by, b, "dbis.cmpack"); err != nil {
		t.Fatal(err)
	}
	pds, err := s.S.ListProcesses(ctx)
	if err != nil || len(pds) == 0 {
		t.Fatal("no case types", err)
	}
	for _, pd := range pds {
		vs, err := s.S.ListVersions(ctx, pd.Key)
		if err != nil {
			t.Fatal(err)
		}
		for _, v := range vs {
			n, err := s.Clone(ctx, by, v.ID, 0)
			if err != nil {
				t.Fatal(err)
			}
			ps, err := s.VersionProblems(ctx, by, n.ID)
			if err != nil {
				t.Fatal(err)
			}
			for _, p := range ps {
				if p.Code != "role-empty" && p.Code != "nobody" {
					t.Logf("%s v%d: %+v", pd.Key, v.No, p)
				}
			}
			if _, err := s.Transition(ctx, by, n.ID, "submit"); err != nil {
				t.Errorf("%s v%d: %v", pd.Key, v.No, err)
			}
		}
	}
}

// A pack made with something this program does not know is refused, not read
// by half.
func TestPackRequires(t *testing.T) {
	pack := func(requires string) error {
		var buf bytes.Buffer
		z := zip.NewWriter(&buf)
		w, _ := z.Create("manifest.json")
		_, _ = w.Write([]byte(`{"name":"x"` + requires + `}`))
		if err := z.Close(); err != nil {
			t.Fatal(err)
		}
		_, err := importer.Parse("x.cmpack", buf.Bytes(), importer.Options{Kind: "pack"})
		return err
	}
	for _, r := range []string{``, `,"requires":[]`, `,"requires":["linked"]`} {
		if err := pack(r); err != nil {
			t.Errorf("%s: %v", r, err)
		}
	}
	if err := pack(`,"requires":["linked","copies"]`); !errors.Is(err, app.ErrInvalid) || !strings.Contains(err.Error(), "this pack needs a newer version: copies") {
		t.Error(err)
	}
}
