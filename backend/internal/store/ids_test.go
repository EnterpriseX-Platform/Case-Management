package store_test

import (
	"context"
	"errors"
	"testing"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/id"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
)

// An id is given once, by the store: whoever saves cannot bring another one,
// and what is made again under its old name is another thing.
func TestIdsAreGivenOnce(t *testing.T) {
	st := testStore(t, "ids-"+id.New())
	ctx := context.Background()
	other := store.WithTenant(ctx, "other-"+id.New())
	type doc struct {
		ID  string `json:"id,omitempty"`
		Key string `json:"key"`
	}
	docs := func(kind, key string) (func(string) (string, error), func() (string, error), func() error) {
		read := func() (string, error) {
			var d doc
			err := st.GetDoc(ctx, kind, key, &d)
			return d.ID, err
		}
		return func(x string) (string, error) {
			if err := st.PutDoc(ctx, kind, key, doc{ID: x, Key: key}); err != nil {
				return "", err
			}
			return read()
		}, read, func() error { return st.DeleteDoc(ctx, kind, key) }
	}
	type thing struct {
		kind, key string
		put       func(brought string) (string, error) // the id it has then
		read      func() (string, error)
		drop      func() error // nil: nothing takes it away
	}
	things := []thing{
		{kind: store.KindProcess, key: "purchase", put: func(x string) (string, error) {
			p := &store.ProcessDef{ID: x, Key: "purchase", Name: "P"}
			err := st.PutProcess(ctx, p)
			return p.ID, err
		}, read: func() (string, error) {
			p, err := st.GetProcess(ctx, "purchase")
			if err != nil {
				return "", err
			}
			return p.ID, nil
		}},
		{kind: store.KindForm, key: "request", put: func(x string) (string, error) {
			f := &store.Form{ID: x, Key: "request", Name: "F"}
			err := st.PutForm(ctx, f)
			return f.ID, err
		}, read: func() (string, error) {
			f, err := st.GetForm(ctx, "request")
			if err != nil {
				return "", err
			}
			return f.ID, nil
		}},
		{kind: store.KindScreen, key: "front", put: func(x string) (string, error) {
			s := &store.Screen{ID: x, Key: "front", Name: "S"}
			err := st.PutScreen(ctx, s)
			return s.ID, err
		}, read: func() (string, error) {
			s, err := st.GetScreen(ctx, "front")
			if err != nil {
				return "", err
			}
			return s.ID, nil
		}},
		{kind: store.KindApp, key: "grants", put: func(x string) (string, error) {
			a := &store.App{ID: x, Key: "grants"}
			err := st.PutApp(ctx, a)
			return a.ID, err
		}, read: func() (string, error) {
			a, err := st.GetApp(ctx, "grants")
			if err != nil {
				return "", err
			}
			return a.ID, nil
		}, drop: func() error { return st.DeleteApp(ctx, "grants") }},
		{kind: store.KindOrg, key: "ORG1", put: func(x string) (string, error) {
			o := &store.Organization{ID: x, Code: "org1", Name: "O"}
			err := st.PutOrg(ctx, o)
			return o.ID, err
		}, read: func() (string, error) {
			o, err := st.GetOrg(ctx, "Org1")
			if err != nil {
				return "", err
			}
			return o.ID, nil
		}, drop: func() error { return st.DeleteOrg(ctx, "org1") }},
		{kind: store.KindRegistration, key: "ann@example.org", put: func(x string) (string, error) {
			r := &store.Registration{ID: x, Email: "Ann@example.org"}
			err := st.PutRegistration(ctx, r)
			return r.ID, err
		}, read: func() (string, error) {
			r, err := st.GetRegistration(ctx, "ann@example.org")
			if err != nil {
				return "", err
			}
			return r.ID, nil
		}},
		{kind: store.KindUser, key: "ann@example.org", put: func(x string) (string, error) {
			u := &store.UserProfile{UID: x, ID: "ann@example.org"}
			err := st.PutUser(ctx, u)
			return u.UID, err
		}, read: func() (string, error) {
			u, err := st.GetUser(ctx, "ann@example.org")
			if err != nil {
				return "", err
			}
			return u.UID, nil
		}},
		{kind: store.KindQueue, key: "desk", put: func(x string) (string, error) {
			q := &store.Queue{ID: x, Key: "desk"}
			err := st.PutQueue(ctx, q)
			return q.ID, err
		}, read: func() (string, error) {
			q, err := st.GetQueue(ctx, "desk")
			if err != nil {
				return "", err
			}
			return q.ID, nil
		}, drop: func() error { return st.DeleteQueue(ctx, "desk") }},
		{kind: store.KindAccess, key: "clerk", put: func(x string) (string, error) {
			a := &store.AccessPolicy{ID: x, Role: "clerk"}
			err := st.PutAccess(ctx, a)
			return a.ID, err
		}, read: func() (string, error) {
			as, err := st.ListAccess(ctx)
			if err != nil || len(as) != 1 {
				return "", err
			}
			return as[0].ID, nil
		}, drop: func() error { return st.DeleteAccess(ctx, "clerk") }},
		{kind: store.KindDashboard, key: "overview", put: func(x string) (string, error) {
			d := &store.Dashboard{UID: x, ID: "overview"}
			err := st.PutDashboard(ctx, d)
			return d.UID, err
		}, read: func() (string, error) {
			ds, err := st.ListDashboards(ctx)
			if err != nil || len(ds) != 1 {
				return "", err
			}
			return ds[0].UID, nil
		}, drop: func() error { return st.DeleteDashboard(ctx, "overview") }},
		{kind: store.KindReport, key: "monthly", put: func(x string) (string, error) {
			r := &store.ReportTemplate{UID: x, ID: "monthly"}
			err := st.PutReportTemplate(ctx, r)
			return r.UID, err
		}, read: func() (string, error) {
			rs, err := st.ListReportTemplates(ctx)
			if err != nil || len(rs) != 1 {
				return "", err
			}
			return rs[0].UID, nil
		}, drop: func() error { return st.DeleteReportTemplate(ctx, "monthly") }},
		{kind: store.KindView, key: "mine", put: func(x string) (string, error) {
			v := &store.WorkView{UID: x, ID: "mine"}
			err := st.PutView(ctx, v)
			return v.UID, err
		}, read: func() (string, error) {
			vs, err := st.ListViews(ctx)
			if err != nil || len(vs) != 1 {
				return "", err
			}
			return vs[0].UID, nil
		}, drop: func() error { return st.DeleteView(ctx, "mine") }},
		{kind: store.KindWebhook, key: "erp", put: func(x string) (string, error) {
			h := &store.Webhook{UID: x, ID: "erp"}
			err := st.PutWebhook(ctx, h)
			return h.UID, err
		}, read: func() (string, error) {
			hs, err := st.ListWebhooks(ctx)
			if err != nil || len(hs) != 1 {
				return "", err
			}
			return hs[0].UID, nil
		}, drop: func() error { return st.DeleteWebhook(ctx, "erp") }},
		{kind: store.KindAssignRule, key: "urgent", put: func(x string) (string, error) {
			r := &store.AssignRule{UID: x, ID: "urgent"}
			err := st.PutAssignRule(ctx, r)
			return r.UID, err
		}, read: func() (string, error) {
			rs, err := st.ListAssignRules(ctx)
			if err != nil || len(rs) != 1 {
				return "", err
			}
			return rs[0].UID, nil
		}, drop: func() error { return st.DeleteAssignRule(ctx, "urgent") }},
	}
	for _, x := range [][2]string{{store.KindList, "list"}, {store.KindFormPart, "formpart"}, {store.KindPurpose, "purpose"}} {
		put, read, drop := docs(x[1], "province")
		things = append(things, thing{kind: x[0], key: "province", put: put, read: read, drop: drop})
	}
	for _, x := range things {
		brought := id.New()
		first, err := x.put(brought)
		if err != nil || !id.Valid(first) || first == brought {
			t.Fatalf("%s: %q %v", x.kind, first, err)
		}
		if again, err := x.put("x@2"); err != nil || again != first {
			t.Fatalf("%s saved again: %q, was %q, %v", x.kind, again, first, err)
		}
		if is, err := x.read(); err != nil || is != first {
			t.Fatalf("%s read: %q, is %q, %v", x.kind, is, first, err)
		}
		for _, ref := range []string{first, x.key} {
			if i, err := st.Ident(ctx, x.kind, ref); err != nil || i.ID != first || i.Key != x.key {
				t.Fatalf("%s by %s: %+v %v", x.kind, ref, i, err)
			}
			if i, err := st.Ident(other, x.kind, ref); !errors.Is(err, store.ErrNotFound) {
				t.Fatalf("%s of another tenant: %+v %v", x.kind, i, err)
			}
		}
		if m, err := st.Idents(ctx, x.kind); err != nil || len(m) != 1 || m[x.key] != first {
			t.Fatalf("%s: %v %v", x.kind, m, err)
		}
		if x.drop == nil {
			continue
		}
		if err := x.drop(); err != nil {
			t.Fatal(err)
		}
		if i, err := st.Ident(ctx, x.kind, first); !errors.Is(err, store.ErrNotFound) {
			t.Fatalf("%s is gone: %+v %v", x.kind, i, err)
		}
		if now, err := x.put(first); err != nil || !id.Valid(now) || now == first {
			t.Fatalf("%s made again: %q %v", x.kind, now, err)
		}
	}
	if _, err := st.Ident(ctx, "session", "x"); err == nil || errors.Is(err, store.ErrNotFound) {
		t.Fatalf("a kind without ids: %v", err)
	}
	if _, err := st.Idents(ctx, "session"); err == nil {
		t.Fatal("a kind without ids")
	}
}

// Names that are ids, names that look like one, and what has no id.
func TestIdsOfNames(t *testing.T) {
	st := testStore(t, "ids-"+id.New())
	ctx := context.Background()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	// a dashboard the builder made is named by its id, for good
	own := id.New()
	for range 2 {
		d := &store.Dashboard{ID: own, UID: id.New()}
		must(st.PutDashboard(ctx, d))
		if d.UID != own {
			t.Fatalf("%q, want its name %q", d.UID, own)
		}
		must(st.DeleteDashboard(ctx, own))
	}
	// nobody chose a form or a sign-in name to be an id
	f, u := &store.Form{Key: "travelrequestwithadvance", Name: "F"}, &store.UserProfile{ID: "departmentofpublicworksx"}
	must(st.PutForm(ctx, f))
	must(st.PutUser(ctx, u))
	if f.ID == f.Key || u.UID == u.ID {
		t.Fatal("a name was taken for an id")
	}
	if i, err := st.Ident(ctx, store.KindForm, f.Key); err != nil || i.ID != f.ID {
		t.Fatalf("a key like an id: %+v %v", i, err)
	}
	// the copy kept for a version is not listed
	must(st.PutForm(ctx, &store.Form{Key: "request@3", Name: "F"}))
	if m, err := st.Idents(ctx, store.KindForm); err != nil || len(m) != 1 {
		t.Fatalf("%v %v", m, err)
	}
	// who is next in turn is a number, not a thing
	q := &store.Queue{Key: "_rr-role:clerk", Cursor: 3}
	must(st.PutQueue(ctx, q))
	if m, err := st.Idents(ctx, store.KindQueue); err != nil || len(m) != 0 || q.ID != "" {
		t.Fatalf("%v %v %q", m, err, q.ID)
	}
	if _, err := st.Ident(ctx, store.KindQueue, q.Key); !errors.Is(err, store.ErrNotFound) {
		t.Fatal(err)
	}
	// other records keep the id they hold themselves
	var d struct{ ID string }
	must(st.PutDoc(ctx, "note", "n1", map[string]string{"id": "n1"}))
	must(st.GetDoc(ctx, "note", "n1", &d))
	if d.ID != "n1" {
		t.Fatalf("%q", d.ID)
	}
}
