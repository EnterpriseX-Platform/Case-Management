package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/app"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/id"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/importer"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
)

var placeRe = regexp.MustCompile(`\{(\w+)\}`)

// Every place of every route is an id that is turned or stands on the list of
// the plain ones: a route that is written tomorrow fails here until somebody
// says which.
func TestEveryPlaceIsKnown(t *testing.T) {
	used := map[string]bool{}
	routes := map[string]bool{}
	for _, r := range routesOf(t) {
		_, route, _ := strings.Cut(r, " ")
		routes[route] = true
		for _, m := range placeRe.FindAllStringSubmatchIndex(route, -1) {
			place, name := route[:m[1]], route[m[2]:m[3]]
			kind := kindAt(route, name)
			for _, p := range pathKinds {
				if p.name == name && p.prefix == place {
					used[place] = true
				}
			}
			if plainVars[place] != "" {
				used[place] = true
			}
			if (kind == "") == (plainVars[place] == "") {
				t.Errorf("%s: {%s} belongs in pathKinds or in plainVars, in one of them", r, name)
			}
		}
	}
	for i, p := range pathKinds {
		if !used[p.prefix] {
			t.Errorf("no route has %s", p.prefix)
		}
		if i > 0 && len(p.prefix) > len(pathKinds[i-1].prefix) {
			t.Errorf("%s stands behind a shorter one", p.prefix)
		}
	}
	for p, why := range plainVars {
		if !used[p] || why == "" {
			t.Errorf("no route has %s, or no reason is given", p)
		}
	}
	for r := range queryKinds {
		if !routes[r] {
			t.Errorf("no route %s", r)
		}
	}
}

// idKit is an organisation with one thing of every kind, all with names.
type idKit struct {
	t    *testing.T
	ctx  context.Context
	svc  *app.Service
	do   func(method, path, user, roles string, body any, head ...string) (int, string)
	uid  string // of amy@b.test
	caze string
}

func newIDKit(t *testing.T) *idKit {
	t.Helper()
	t.Setenv("PUBLIC_WEB_URL", "http://case.example.test")
	ctx := t.Context()
	svc := app.New(store.NewMemory(), nil, []byte("secret"))
	srv := &Server{S: svc}
	srv.limOnce.Do(func() { srv.lim = &limiter{rate: 1e6, burst: 1e6, buckets: map[string]*bucket{}} })
	h := srv.Handler()
	k := &idKit{t: t, ctx: ctx, svc: svc}
	k.do = func(method, path, user, roles string, body any, head ...string) (int, string) {
		b := ""
		if body != nil {
			raw, err := json.Marshal(body)
			if err != nil {
				t.Fatal(err)
			}
			b = string(raw)
		}
		r := httptest.NewRequest(method, path, strings.NewReader(b))
		r.Header.Set("Content-Type", "application/json")
		if user != "" {
			r.Header.Set("X-User", user)
			r.Header.Set("X-Roles", roles)
		}
		for i := 0; i+1 < len(head); i += 2 {
			r.Header.Set(head[i], head[i+1])
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w.Code, w.Body.String()
	}
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	portal := store.Screen{Key: "front-page", Name: "Front", Kind: "portal", Layout: map[string]any{"rows": []any{}}}
	must(svc.S.PutScreen(ctx, &portal))
	must(svc.S.PutForm(ctx, &store.Form{Key: "letter", Name: "Letter", Version: 1, Schema: map[string]any{"fields": []any{}}}))
	must(svc.S.PutDashboard(ctx, &store.Dashboard{ID: "figures", Name: "Figures", Owner: "boss", Rev: 1, Widgets: []store.Widget{}}))
	must(svc.S.PutReportTemplate(ctx, &store.ReportTemplate{ID: "monthly", Name: "Monthly", Owner: "boss", Rev: 1, Columns: []string{"number"}}))
	must(svc.S.PutQueue(ctx, &store.Queue{Key: "desk", Name: "Desk"}))
	must(svc.S.PutOrg(ctx, &store.Organization{Code: "AG1", Name: "Agency", Active: true}))
	must(svc.S.PutView(ctx, &store.WorkView{ID: "mine", Name: "Mine", Owner: "boss", Columns: []store.ViewColumn{{Key: "number"}}}))
	must(svc.S.PutWebhook(ctx, &store.Webhook{ID: "erp", Name: "ERP", URL: "https://erp.example.test/hook", Events: []string{"*"}}))
	must(svc.S.PutAssignRule(ctx, &store.AssignRule{ID: "first", Name: "First", Order: 1, When: []store.ViewRule{}, Then: store.AssignAction{Mode: "keep"}}))
	for _, key := range []string{"alpha", "beta"} {
		c := store.AppContent{Name: store.Text{Th: key}, Roles: []store.AppRole{{Key: "clerk", Name: store.Text{Th: "clerk"}}},
			Site: &store.AppSite{On: key == "alpha", Title: store.Text{Th: "site"}, Pages: []store.SitePage{{Key: "front-page", Title: store.Text{Th: "page"}}}, Accounts: "none"}}
		d := c // only its builder works with the case type
		d.Parts = []store.AppPart{{Process: "req", VersionNo: 1}}
		must(svc.S.PutApp(ctx, &store.App{Key: key, Status: "live", Live: 1, Last: 1, Draft: d, Team: []store.AppDuty{{User: "owner-" + key, Duty: "owner"}}}))
		c.Screens = []store.Screen{portal}
		must(svc.S.PutAppRelease(ctx, &store.AppRelease{App: key, No: 1, Status: "live", Content: c}))
	}
	des := app.Actor{ID: "d", Roles: []string{app.RoleDesigner}}
	apr := app.Actor{ID: "a", Roles: []string{app.RoleApprover}}
	made := map[string]string{} // version by case type
	for _, key := range []string{"req", "other"} {
		_, err := svc.CreateProcess(ctx, des, store.ProcessDef{Key: key, Name: "Request " + key})
		must(err)
		v, _, err := svc.CreateDraft(ctx, des, key, waitFlow, "", 2027)
		must(err)
		made[key] = v.ID
		_, err = svc.Transition(ctx, des, v.ID, "submit")
		must(err)
		for _, x := range []string{"approve", "publish"} {
			_, err = svc.Transition(ctx, apr, v.ID, x)
			must(err)
		}
	}
	for _, key := range []string{"alpha", "beta"} {
		a, err := svc.S.GetApp(ctx, key)
		must(err)
		a.Draft.Parts = []store.AppPart{{Process: "req", VersionID: made["req"], VersionNo: 1}}
		must(svc.S.PutApp(ctx, a))
	}
	_, err := svc.SaveList(ctx, app.SystemActor("seed", app.RoleAdmin, app.RoleDesigner), "colours", "", app.List{Name: "Colours"})
	must(err)

	c, b := k.do("POST", "/api/users", "boss", app.RoleAdmin, map[string]any{"email": " Amy@B.test ", "name": "Amy", "roles": []string{"reviewer"}})
	var u store.UserProfile
	if c != 200 || json.Unmarshal([]byte(b), &u) != nil || u.ID != "amy@b.test" || !u.Active || !id.Valid(u.UID) {
		t.Fatalf("a person is added: %d %s", c, b)
	}
	k.uid = u.UID
	c, b = k.do("POST", "/api/cases", "zoe", "clerk", map[string]any{"processKey": k.id(store.KindProcess, "req"), "title": "One"})
	var cs struct{ ID, Number, ProcessKey, ProcessID string }
	if c != 200 || json.Unmarshal([]byte(b), &cs) != nil || cs.ProcessKey != "req" || cs.ProcessID != k.id(store.KindProcess, "req") {
		t.Fatalf("a case is opened by the id of its type: %d %s", c, b)
	}
	k.caze = cs.ID
	return k
}

func (k *idKit) id(kind, key string) string {
	k.t.Helper()
	x := k.svc.ID(k.ctx, kind, key)
	if !id.Valid(x) {
		k.t.Fatalf("%s %s has the id %q", kind, key, x)
	}
	return x
}

func (k *idKit) admin(method, path string, body any) (int, string) {
	return k.do(method, path, "boss", app.RoleAdmin, body)
}

var timeRe = regexp.MustCompile(`\d{4}-\d\d-\d\dT[\d:.]+(Z|[+-]\d\d:\d\d)`)

// tidy is an answer without the moment it was given; of a file nothing is
// compared, one is packed anew each time.
func tidy(body string) string {
	if !strings.HasPrefix(body, "{") && !strings.HasPrefix(body, "[") {
		return ""
	}
	return timeRe.ReplaceAllString(body, "then")
}

// An address with the id answers what the one with the name answers.
func TestReadByIDAsByKey(t *testing.T) {
	k := newIDKit(t)
	for _, x := range []struct{ kind, key, path string }{
		{store.KindProcess, "req", "/api/processes/%s"},
		{store.KindProcess, "req", "/api/processes/%s/versions"},
		{store.KindProcess, "req", "/api/processes/%s/uses"},
		{store.KindProcess, "req", "/api/uses/process/%s"},
		{store.KindProcess, "req", "/api/uses/field/%s.amount"},
		{store.KindProcess, "req", "/api/privacy/due/%s"},
		{store.KindProcess, "req", "/api/apps/alpha/datasets/fields/%s"},
		{store.KindProcess, "req", "/api/import-targets/cases:%s"},
		{store.KindProcess, "req", "/api/cases?process=%s"},
		{store.KindProcess, "req", "/api/dashboard?process=%s"},
		{store.KindProcess, "req", "/api/monitor/cases?process=%s"},
		{store.KindProcess, "req", "/api/pick-asks?type=%s"},
		{store.KindForm, "letter", "/api/forms/%s"},
		{store.KindForm, "letter", "/api/forms/%s/versions"},
		{store.KindForm, "letter", "/api/uses/form/%s"},
		{store.KindScreen, "front-page", "/api/screens/%s"},
		{store.KindScreen, "front-page", "/api/screens/%s/versions"},
		{store.KindScreen, "front-page", "/api/apps/alpha/site/pages/%s"},
		{store.KindApp, "alpha", "/api/apps/%s"},
		{store.KindApp, "alpha", "/api/apps/%s/releases/1"},
		{store.KindApp, "alpha", "/api/apps/%s/site"},
		{store.KindApp, "alpha", "/api/apps/%s/systems"},
		{store.KindApp, "alpha", "/api/apps/%s/open-data"},
		{store.KindApp, "alpha", "/api/public/host?app=%s"},
		{store.KindList, "colours", "/api/lists/%s"},
		{store.KindList, "colours", "/api/lists/%s/entries"},
		{store.KindList, "colours", "/api/lists/%s/uses"},
		{store.KindList, "colours", "/api/lists/%s/history"},
		{store.KindDashboard, "figures", "/api/dashboards/%s"},
		{store.KindDashboard, "figures", "/api/dashboards/%s/versions"},
		{store.KindDashboard, "figures", "/api/uses/dashboard/%s"},
		{store.KindReport, "monthly", "/api/report-templates/%s"},
		{store.KindReport, "monthly", "/api/report-templates/%s/versions"},
		{store.KindUser, "amy@b.test", "/api/people/%s"},
		{store.KindOrg, "AG1", "/api/people?org=%s"},
	} {
		c1, byKey := k.admin("GET", fmt.Sprintf(x.path, x.key), nil)
		c2, byID := k.admin("GET", fmt.Sprintf(x.path, k.id(x.kind, x.key)), nil)
		if c1 != 200 || c2 != c1 || tidy(byID) != tidy(byKey) {
			t.Errorf("%s\nby key %d %.300s\nby id  %d %.300s", x.path, c1, byKey, c2, byID)
		}
	}
	// every address there is to read, whatever it answers here
	names := map[string]string{store.KindProcess: "req", store.KindForm: "letter", store.KindScreen: "front-page", store.KindApp: "alpha", store.KindList: "colours",
		store.KindDashboard: "figures", store.KindReport: "monthly", store.KindUser: "amy@b.test"}
	others := map[string]string{"{no}": "1", "{set}": "none", "{file}": "none.csv", "{kind}": "form"}
	for _, r := range routesOf(t) {
		route, read := strings.CutPrefix(r, "GET ")
		if !read {
			continue
		}
		turned := false
		fill := func(ref func(kind, key string) string) string {
			return placeRe.ReplaceAllStringFunc(route, func(v string) string {
				kind := kindAt(route, strings.Trim(v, "{}"))
				turned = turned || kind != ""
				switch {
				case kind == placeTarget:
					return "list:" + ref(store.KindList, names[store.KindList])
				case kind == placeUse:
					return ref(store.KindForm, names[store.KindForm])
				case kind != "" && names[kind] == "":
					t.Errorf("%s: no %s to ask for", r, kind)
				case kind != "":
					return ref(kind, names[kind])
				case others[v] != "":
					return others[v]
				}
				return "x"
			})
		}
		byKey, byID := fill(func(_, key string) string { return key }), fill(k.id)
		if !turned {
			continue
		}
		c1, b1 := k.admin("GET", byKey, nil)
		c2, b2 := k.admin("GET", byID, nil)
		if c2 != c1 || tidy(b2) != tidy(b1) {
			t.Errorf("%s\nby key %d %.300s\nby id  %d %.300s", r, c1, b1, c2, b2)
		}
	}
	// the app of the request, and its pages as the public sees them
	for _, path := range []string{"/api/public/site", "/api/public/site/pages/%s", "/api/cases", "/api/ids"} {
		at := func(page, app string) (int, string) {
			p := path
			if strings.Contains(p, "%s") {
				p = fmt.Sprintf(p, page)
			}
			return k.do("GET", p, "boss", "cm:admin", nil, "X-App", app)
		}
		c1, byKey := at("front-page", "alpha")
		c2, byID := at(k.id(store.KindScreen, "front-page"), k.id(store.KindApp, "alpha"))
		if c1 != 200 || c2 != c1 || byID != byKey {
			t.Errorf("%s\nby key %d %.300s\nby id  %d %.300s", path, c1, byKey, c2, byID)
		}
	}
	// id is the one of addresses, key what menus hold
	for path, key := range map[string]string{"/api/dashboards/figures": "figures", "/api/report-templates/monthly": "monthly"} {
		var x map[string]any
		_, b := k.admin("GET", path, nil)
		if json.Unmarshal([]byte(b), &x) != nil || !id.Valid(fmt.Sprint(x["id"])) || x["key"] != key || x["uid"] != nil {
			t.Errorf("%s: %s", path, b)
		}
	}
	for path, key := range map[string]string{"/api/views": "mine", "/api/webhooks": "erp", "/api/assign-rules": "first"} {
		var l []map[string]any
		_, b := k.admin("GET", path, nil)
		if json.Unmarshal([]byte(b), &l) != nil || len(l) != 1 || !id.Valid(fmt.Sprint(l[0]["id"])) || l[0]["key"] != key || l[0]["uid"] != nil {
			t.Errorf("%s: %s", path, b)
		}
	}
}

// What is saved by its id is the thing with that name, and nothing beside it.
func TestWriteByID(t *testing.T) {
	k := newIDKit(t)
	st := k.svc.S
	// as a page does: read, change, send back
	for _, x := range []struct {
		kind, key, path string
		name            func() string
	}{
		{store.KindProcess, "req", "/api/processes/", func() string { p, _ := st.GetProcess(k.ctx, "req"); return p.Name }},
		{store.KindForm, "letter", "/api/forms/", func() string { f, _ := st.GetForm(k.ctx, "letter"); return f.Name }},
		{store.KindScreen, "front-page", "/api/screens/", func() string { s, _ := st.GetScreen(k.ctx, "front-page"); return s.Name }},
		{store.KindDashboard, "figures", "/api/dashboards/", func() string {
			ds, _ := st.ListDashboards(k.ctx)
			return ds[slices.IndexFunc(ds, func(d *store.Dashboard) bool { return d.ID == "figures" })].Name
		}},
		{store.KindReport, "monthly", "/api/report-templates/", func() string {
			ts, _ := st.ListReportTemplates(k.ctx)
			return ts[slices.IndexFunc(ts, func(r *store.ReportTemplate) bool { return r.ID == "monthly" })].Name
		}},
	} {
		at := k.id(x.kind, x.key)
		before, _ := st.Idents(k.ctx, x.kind)
		var m map[string]any
		if c, b := k.admin("GET", x.path+at, nil); c != 200 || json.Unmarshal([]byte(b), &m) != nil {
			t.Fatal(x.path, c, b)
		}
		m["name"] = "Renamed"
		if c, b := k.admin("PUT", x.path+at, m); c != 200 || !strings.Contains(b, at) {
			t.Fatal(x.path, c, b)
		}
		after, _ := st.Idents(k.ctx, x.kind)
		if x.name() != "Renamed" || len(after) != len(before) || after[x.key] != at {
			t.Errorf("%s: %q %v %v", x.path, x.name(), before, after)
		}
	}
	for _, x := range []struct {
		kind, key, path string
		body            map[string]any
	}{
		{store.KindQueue, "desk", "/api/queues/", map[string]any{"name": "Renamed"}},
		{store.KindOrg, "AG1", "/api/organizations/", map[string]any{"name": "Renamed", "active": true}},
		{store.KindUser, "amy@b.test", "/api/users/", map[string]any{"name": "Renamed", "active": true, "email": "amy@b.test"}},
		{store.KindView, "mine", "/api/views/", map[string]any{"name": "Renamed", "columns": []any{map[string]any{"key": "number"}}}},
		{store.KindWebhook, "erp", "/api/webhooks/", map[string]any{"name": "Renamed", "url": "https://erp.example.test/hook", "events": []string{"*"}}},
		{store.KindAssignRule, "first", "/api/assign-rules/", map[string]any{"name": "Renamed", "when": []any{}, "then": map[string]any{"mode": "keep"}}},
	} {
		at := k.id(x.kind, x.key)
		before, _ := st.Idents(k.ctx, x.kind)
		c, b := k.admin("PUT", x.path+at, x.body)
		after, _ := st.Idents(k.ctx, x.kind)
		if c != 200 || !strings.Contains(b, "Renamed") || !strings.Contains(b, at) || len(after) != len(before) || after[x.key] != at {
			t.Errorf("%s: %d %s %v", x.path, c, b, after)
		}
	}
	if c, b := k.admin("POST", "/api/assign-rules/order", map[string]any{"ids": []string{id.New()}}); c != 404 {
		t.Error("an order with a rule nobody has:", c, b)
	}
	var l struct{ Rev string }
	at := k.id(store.KindList, "colours")
	if _, b := k.admin("GET", "/api/lists/"+at, nil); json.Unmarshal([]byte(b), &l) != nil || l.Rev == "" {
		t.Fatal(b)
	}
	if c, b := k.admin("PUT", "/api/lists/"+at, map[string]any{"rev": l.Rev, "list": map[string]any{"name": "Renamed"}}); c != 200 || !strings.Contains(b, `"key":"colours"`) {
		t.Error(c, b)
	}
	if c, b := k.admin("DELETE", "/api/queues/"+k.id(store.KindQueue, "desk"), nil); c != 200 {
		t.Error(c, b)
	}
	if _, err := st.GetQueue(k.ctx, "desk"); err == nil {
		t.Error("the queue is still there")
	}

	// a new thing gets an id of its own, whatever the page sends
	mine := id.New()
	for path, body := range map[string]map[string]any{
		"/api/dashboards/new":       {"id": mine, "name": "New", "widgets": []any{}},
		"/api/report-templates/new": {"id": mine, "name": "New", "columns": []string{"number"}},
		"/api/views/new":            {"id": mine, "name": "New", "columns": []any{map[string]any{"key": "number"}}},
		"/api/webhooks/new":         {"id": mine, "name": "New", "url": "https://erp.example.test/hook", "events": []string{"*"}},
		"/api/assign-rules/new":     {"id": mine, "name": "New", "when": []any{}, "then": map[string]any{"mode": "keep"}},
	} {
		var x struct{ ID, Key string }
		c, b := k.admin("PUT", path, body)
		if c != 200 || json.Unmarshal([]byte(b), &x) != nil || !id.Valid(x.ID) || x.ID == mine || x.Key == mine {
			t.Errorf("%s: %d %s", path, c, b)
		}
	}
}

// An id nobody has is not there for any method, and nothing is made of it.
func TestUnknownID(t *testing.T) {
	k := newIDKit(t)
	kinds := []string{store.KindProcess, store.KindForm, store.KindScreen, store.KindApp, store.KindList, store.KindFormPart, store.KindPurpose, store.KindOrg, store.KindQueue,
		store.KindUser, store.KindAccess, store.KindDashboard, store.KindReport, store.KindView, store.KindWebhook, store.KindAssignRule}
	count := func() (out []int) {
		for _, kind := range kinds {
			m, err := k.svc.S.Idents(k.ctx, kind)
			if err != nil {
				t.Fatal(err)
			}
			out = append(out, len(m))
		}
		return out
	}
	k.admin("GET", "/api/me", nil) // whoever calls is noted as a person
	before, tried := count(), 0
	for _, r := range routesOf(t) {
		method, route, _ := strings.Cut(r, " ")
		if strings.HasPrefix(route, "/api/me/site") { // for accounts of the public
			continue
		}
		turned := false
		path := placeRe.ReplaceAllStringFunc(route, func(v string) string {
			switch kind := kindAt(route, strings.Trim(v, "{}")); {
			case kind == placeTarget:
				turned = true
				return "cases:" + id.New()
			case kind != "":
				turned = true
				return id.New()
			case v == "{kind}":
				return "form"
			}
			return "x"
		})
		if !turned {
			continue
		}
		tried++
		if c, b := k.admin(method, path, map[string]any{"name": "Made", "rev": 0}); c != 404 {
			t.Errorf("%s: %d %.200s", r, c, b)
		}
	}
	if after := count(); tried < 80 || !slices.Equal(before, after) {
		t.Errorf("%d tried; before %v after %v", tried, before, after)
	}
	// a filter finds nothing, a body is refused
	if c, b := k.admin("GET", "/api/cases?process="+id.New(), nil); c != 200 || strings.TrimSpace(b) != "[]" {
		t.Error(c, b)
	}
	for path, body := range map[string]map[string]any{
		"/api/cases":                {"processKey": id.New()},
		"/api/apps/alpha/adopt":     {"process": id.New()},
		"/api/continuable":          {"type": id.New()},
		"/api/people-change":        {"ids": []string{id.New()}, "active": false},
		"/api/assign-rules/preview": {"caseType": id.New()},
	} {
		if c, b := k.admin("POST", path, body); c != 404 {
			t.Errorf("%s: %d %s", path, c, b)
		}
	}
	// and one of another organisation is one nobody has
	there := store.WithTenant(k.ctx, "elsewhere")
	if err := k.svc.S.PutForm(there, &store.Form{Key: "secret", Name: "Secret", Schema: map[string]any{}}); err != nil {
		t.Fatal(err)
	}
	x, err := k.svc.S.Ident(there, store.KindForm, "secret")
	if err != nil || !id.Valid(x.ID) {
		t.Fatal(x, err)
	}
	if c, b := k.admin("GET", "/api/forms/"+x.ID, nil); c != 404 {
		t.Error(c, b)
	}
}

// Asking with the id opens nothing that is closed to the name.
func TestRightsByIDAsByKey(t *testing.T) {
	k := newIDKit(t)
	if c, b := k.admin("PUT", "/api/access/shut", map[string]any{"entries": []any{map[string]any{"target": "case:req", "level": "none"}}}); c != 200 {
		t.Fatal(c, b)
	}
	req, alpha, beta := k.id(store.KindProcess, "req"), k.id(store.KindApp, "alpha"), k.id(store.KindApp, "beta")
	c1, b1 := k.do("POST", "/api/cases", "ian", "shut", map[string]any{"processKey": "req"})
	c2, b2 := k.do("POST", "/api/cases", "ian", "shut", map[string]any{"processKey": req})
	if c1 != 403 || c2 != c1 || b2 != b1 {
		t.Errorf("a closed case type: %d %s, by id %d %s", c1, b1, c2, b2)
	}
	c1, b1 = k.do("GET", "/api/cases?process=req", "ian", "shut", nil)
	c2, b2 = k.do("GET", "/api/cases?process="+req, "ian", "shut", nil)
	if c2 != c1 || b2 != b1 || strings.Contains(b2, k.caze) {
		t.Errorf("its cases: %d %s, by id %d %s", c1, b1, c2, b2)
	}
	for ref, want := range map[string]int{"alpha": 200, alpha: 200, "beta": 403, beta: 403} {
		if c, b := k.do("GET", "/api/audit?app="+ref, "owner-alpha", "clerk", nil); c != want {
			t.Errorf("the audit log of %s for the owner of alpha: %d %s", ref, c, b)
		}
	}
	// what the trail noted by name is found by id, with and without the word for it
	if c, b := k.admin("PUT", "/api/queues/desk", map[string]any{"name": "Desk 2"}); c != 200 {
		t.Fatal(c, b)
	}
	list, queue := k.id(store.KindList, "colours"), k.id(store.KindQueue, "desk")
	for _, q := range []string{"entity=queue&ref=" + queue, "ref=" + queue, "entity=list&ref=" + list, "ref=" + list, "ref=list/" + list} {
		_, b := k.admin("GET", "/api/audit?"+q, nil)
		if want := map[bool]string{true: `"ref":"desk"`, false: `"ref":"list/colours"`}[strings.Contains(q, queue)]; !strings.Contains(b, want) {
			t.Errorf("%s: %s", q, b)
		}
	}

	// another system stays in its own app
	sa, err := k.svc.AddServiceAccount(k.ctx, app.SystemActor("seed", app.RoleAdmin, app.RoleDesigner), "alpha", app.ServiceAccount{Name: "ERP", Roles: []string{"clerk"}}, 10)
	if err != nil {
		t.Fatal(err)
	}
	for _, x := range []struct {
		path, app string
		want      int
	}{
		{"/api/cases", "", 200}, {"/api/cases", "alpha", 200}, {"/api/cases", alpha, 200}, {"/api/cases", "beta", 403}, {"/api/cases", beta, 403},
		{"/api/apps/alpha/openapi.json", "", 200}, {"/api/apps/" + alpha + "/openapi.json", "", 200}, {"/api/apps/beta/openapi.json", "", 403}, {"/api/apps/" + beta + "/openapi.json", "", 403},
		{"/api/ids", "", 403},
	} {
		head := []string{"Authorization", "Bearer " + sa.Secret}
		if x.app != "" {
			head = append(head, "X-App", x.app)
		}
		if c, b := k.do("GET", x.path, "", "", nil, head...); c != x.want {
			t.Errorf("a system at %s in %q: %d %.200s", x.path, x.app, c, b)
		}
	}
	if c, b := k.do("GET", "/api/ids", "", "", nil); c != 401 && c != 403 {
		t.Error("the ids for a stranger:", c, b)
	}
}

// What a visitor gets names only what the site shows.
func TestSiteAndItsIDs(t *testing.T) {
	k := newIDKit(t)
	alpha, beta := k.id(store.KindApp, "alpha"), k.id(store.KindApp, "beta")
	c, b := k.do("GET", "/api/public/site", "", "", nil, "X-App", alpha)
	var x struct {
		App, AppID string
		Pages      []struct{ ID, Key string }
		IDs        map[string]map[string]string
	}
	if c != 200 || json.Unmarshal([]byte(b), &x) != nil || x.App != "alpha" || x.AppID != alpha || len(x.Pages) != 1 || x.Pages[0].ID != k.id(store.KindScreen, "front-page") {
		t.Fatal(c, b)
	}
	if len(x.IDs["app"]) != 1 || x.IDs["app"]["alpha"] != alpha || len(x.IDs["screen"]) != 1 || len(x.IDs["process"]) != 0 {
		t.Error("the ids of the site:", x.IDs)
	}
	for ref, want := range map[string]int{"alpha": 200, alpha: 200, "beta": 404, beta: 404, id.New(): 404, "no%20app": 404, "": 404} {
		c, b := k.do("GET", "/api/public/host?app="+ref, "", "", nil)
		if c != want || want == 200 && (!strings.Contains(b, `"app":"alpha"`) || !strings.Contains(b, `"appId":"`+alpha+`"`) || !strings.Contains(b, `"main":"http://case.example.test"`)) {
			t.Errorf("host?app=%s: %d %s", ref, c, b)
		}
	}

	// the feed leads there by the id; a reader knows an entry by its guid, which stays
	news := store.NewsContent{Title: store.Text{Th: "ข่าว"}, Public: true}
	if err := k.svc.S.PutNews(k.ctx, &store.News{ID: "open", State: "done", Live: &news, Draft: news}); err != nil {
		t.Fatal(err)
	}
	base := "http://case.example.test" + k.svc.TenantPath(k.ctx) + "/site/"
	for _, ref := range []string{"alpha", alpha} {
		_, b := k.do("GET", "/api/public/news.rss?app="+ref, "", "", nil)
		if !strings.Contains(b, "<guid>"+base+"alpha/news/open</guid>") || !strings.Contains(b, "<link>"+base+alpha+"/news/open</link>") {
			t.Errorf("the feed of %s: %s", ref, b)
		}
	}
	// so does the page a phone keeps
	if c, b := k.do("GET", "/api/apps/"+alpha+"/manifest", "boss", app.RoleAdmin, nil); c != 200 || !strings.Contains(b, `"id":"`+k.svc.TenantPath(k.ctx)+`/a/alpha`) || !strings.Contains(b, `"start_url":"`+k.svc.TenantPath(k.ctx)+`/a/`+alpha) {
		t.Error("the manifest:", c, b)
	}

	// an account of the public: the bare id outside, web: inside
	acc := id.New()
	if err := k.svc.S.PutDoc(k.ctx, "outside", outsideID+acc, &app.Outsider{ID: outsideID + acc, Name: "Somsri", Email: "s@b.test", Active: true, App: "alpha"}); err != nil {
		t.Fatal(err)
	}
	if c, b := k.admin("GET", "/api/site-accounts", nil); c != 200 || !strings.Contains(b, `"id":"`+acc+`"`) {
		t.Error(c, b)
	}
	for _, ref := range []string{acc, outsideID + acc} {
		if c, b := k.admin("PUT", "/api/site-accounts/"+ref, map[string]any{"active": false}); c != 200 || !strings.Contains(b, `"id":"`+acc+`"`) {
			t.Error(ref, c, b)
		}
	}
}

// A notice is kept with names and goes out with ids.
func TestNoticesWithIDs(t *testing.T) {
	k := newIDKit(t)
	if err := k.svc.S.AddNotification(k.ctx, &store.Notification{ID: id.New(), User: "boss", At: time.Now(), Kind: "info", Title: "Look", Link: "/a/alpha/cases/" + k.caze, App: "alpha"}); err != nil {
		t.Fatal(err)
	}
	alpha := k.id(store.KindApp, "alpha")
	for _, in := range []string{"", "alpha", alpha} {
		c, b := k.do("GET", "/api/notifications", "boss", app.RoleAdmin, nil, "X-App", in)
		if c != 200 || !strings.Contains(b, `"link":"/a/`+alpha+`/cases/`+k.caze+`"`) || !strings.Contains(b, `"appId":"`+alpha+`"`) {
			t.Errorf("in %q: %d %s", in, c, b)
		}
	}
	c, b := k.do("GET", "/api/me", "kim@ids.test", "clerk", nil) // nobody else signs in as: a person is noted once in five minutes
	var me struct{ ID, UID string }
	if c != 200 || json.Unmarshal([]byte(b), &me) != nil || me.ID != "kim@ids.test" || !id.Valid(me.UID) {
		t.Error(c, b)
	}
}

// A name that looks like an id is refused for what a person makes, and goes on
// where it is there already.
func TestNameThatLooksLikeAnID(t *testing.T) {
	k := newIDKit(t)
	name := "averylongnameofonething2"
	if !id.Valid(name) {
		t.Fatal("this name has to look like an id")
	}
	for path, body := range map[string]map[string]any{
		"/api/processes":         {"key": strings.ToUpper(name[:1]) + name[1:], "name": "X"},
		"/api/apps":              {"key": name, "name": map[string]string{"th": "X"}},
		"/api/forms/letter/copy": {"key": name, "name": "X"},
	} {
		if c, b := k.admin("POST", path, body); c != 400 || !strings.Contains(b, "the key "+name+" looks like an id: choose a readable one") {
			t.Errorf("%s: %d %s", path, c, b)
		}
	}
	if err := k.svc.S.PutForm(k.ctx, &store.Form{Key: name, Name: "Old", Version: 1, Schema: map[string]any{"fields": []any{}}}); err != nil {
		t.Fatal(err)
	}
	if c, b := k.admin("PUT", "/api/forms/"+name, map[string]any{"name": "Newer", "schema": map[string]any{"fields": []any{}}}); c != 200 {
		t.Fatal(c, b)
	}
	if f, err := k.svc.S.GetForm(k.ctx, name); err != nil || f.Name != "Newer" {
		t.Error(f, err)
	}
}

// Figures and exports with ids are those of the names.
func TestBodiesWithIDs(t *testing.T) {
	k := newIDKit(t)
	req, other := k.id(store.KindProcess, "req"), k.id(store.KindProcess, "other")
	widget := func(process string) map[string]any {
		return map[string]any{"type": "figures", "measures": []any{map[string]any{"label": "Cases", "agg": "count", "process": process}}}
	}
	for _, drill := range []map[string]any{nil, {"row": "Cases"}} {
		ask := func(filter, measure string) (int, string) {
			in := map[string]any{"widget": widget(measure), "filter": map[string]any{"days": 30, "process": filter}}
			if drill != nil {
				in["drill"] = drill
			}
			return k.admin("POST", "/api/dashboards/query", in)
		}
		_, byKey := ask("req", "")
		for _, x := range [][4]string{{"req", "", req, ""}, {"", "req", "", req}, {"req", "req", req, req}} {
			c1, b1 := ask(x[0], x[1])
			c2, b2 := ask(x[2], x[3])
			if c1 != 200 || c2 != c1 || b1 != b2 {
				t.Errorf("drill %v %v: by key %d %s, by id %d %s", drill, x, c1, b1, c2, b2)
			}
		}
		if c, b := ask(other, ""); c != 200 || b == byKey {
			t.Errorf("drill %v: another case type has the same figures: %d %s", drill, c, b)
		}
		for _, x := range [][2]string{{id.New(), ""}, {"", id.New()}} {
			if c, b := ask(x[0], x[1]); c != 404 {
				t.Errorf("drill %v: an id nobody has: %d %s", drill, c, b)
			}
		}
	}

	ws, err := k.svc.S.ListWork(k.ctx, store.WorkFilter{CaseID: k.caze})
	if err != nil || len(ws) != 1 {
		t.Fatal(ws, err)
	}
	if c, b := k.admin("POST", "/api/work/"+ws[0].ID+"/reassign", map[string]any{"assignee": k.uid}); c != 200 || !strings.Contains(b, `"assignee":"amy@b.test"`) || !strings.Contains(b, `"processId":"`+req+`"`) {
		t.Fatal(c, b)
	}
	cs, err := k.svc.S.GetCase(k.ctx, k.caze)
	if err != nil {
		t.Fatal(err)
	}
	rows := func(assignee, process string) string {
		c, b := k.admin("POST", "/api/exports/cases?format=xlsx", map[string]any{"process": process, "assignee": assignee, "columns": []string{"number"}})
		if c != 200 {
			t.Fatal(c, b)
		}
		table, err := importer.Rows("cases.xlsx", []byte(b))
		if err != nil {
			t.Fatal(err)
		}
		return fmt.Sprint(table)
	}
	for _, x := range [][2]string{{"amy@b.test", "req"}, {k.uid, "req"}, {k.uid, req}} {
		if got := rows(x[0], x[1]); !strings.Contains(got, cs.Number) {
			t.Errorf("the cases of %v: %s", x, got)
		}
	}
	if got := rows("boss", req); strings.Contains(got, cs.Number) {
		t.Error("the case is not theirs:", got)
	}
	if c, b := k.admin("POST", "/api/exports/cases?format=xlsx", map[string]any{"assignee": id.New()}); c != 404 {
		t.Error(c, b)
	}
}

// People are added by a body: no e-mail address in a path.
func TestAddPerson(t *testing.T) {
	k := newIDKit(t)
	if c, b := k.admin("POST", "/api/users", map[string]any{"email": "AMY@b.test", "name": "Another"}); c != 409 || !strings.Contains(b, "an account with this e-mail already exists") {
		t.Error("the second time:", c, b)
	}
	if u, err := k.svc.S.GetUser(k.ctx, "amy@b.test"); err != nil || u.Name != "Amy" || u.UID != k.uid {
		t.Error(u, err)
	}
	for _, e := range []string{"", "amy", "Amy <amy@c.test>"} {
		if c, b := k.admin("POST", "/api/users", map[string]any{"email": e}); c != 400 {
			t.Errorf("%q: %d %s", e, c, b)
		}
	}
	if c, _ := k.do("POST", "/api/users", "sup", app.RoleSupervisor, map[string]any{"email": "new@b.test"}); c != 403 {
		t.Error("a supervisor adds a person:", c)
	}
	// somebody away is stood in for by whoever the page names with the uid
	if c, b := k.do("PUT", "/api/me/profile", "zoe", "clerk", map[string]any{"ooo": map[string]any{"delegate": k.uid}}); c != 200 || !strings.Contains(b, `"delegate":"amy@b.test"`) {
		t.Error(c, b)
	}
	if c, b := k.admin("GET", "/api/users", nil); c != 200 || !strings.Contains(b, `"uid":"`+k.uid+`"`) {
		t.Error(c, b)
	}
	if c, b := k.do("GET", "/api/users", "zoe", "clerk", nil); c != 200 || !strings.Contains(b, `"uid":"`+k.uid+`"`) {
		t.Error("the short form:", c, b)
	}
}
