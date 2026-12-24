package app_test

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/app"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/id"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/importer"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/starters"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
)

const memoFlow = `<?xml version="1.0"?><definitions xmlns="http://www.omg.org/spec/BPMN/20100524/MODEL" xmlns:cm="http://enterprisex.io/schema/cm/1.0">
<process id="memo" name="Memo"><startEvent id="s"/><userTask id="write" name="Write" cm:role="writer" cm:form="memo-form"/><endEvent id="e"/>
<sequenceFlow id="f1" sourceRef="s" targetRef="write"/><sequenceFlow id="f2" sourceRef="write" targetRef="e"/></process></definitions>`

// moduleFolders are two modules made up here: "buy", the sample pack of the
// repository with an app around it, and "memo", with a page and a dashboard.
func moduleFolders(t *testing.T) fstest.MapFS {
	t.Helper()
	m := fstest.MapFS{"readme.txt": {Data: []byte("x")}, "nothing/here.txt": {Data: []byte("x")}}
	src := os.DirFS("../../../packs/purchase-request")
	if err := fs.WalkDir(src, ".", func(p string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			var b []byte
			b, err = fs.ReadFile(src, p)
			m["buy/"+p] = &fstest.MapFile{Data: b}
		}
		return err
	}); err != nil {
		t.Fatal(err)
	}
	put := func(name, s string) { m[name] = &fstest.MapFile{Data: []byte(s)} }
	put("buy/manifest.json", strings.Replace(string(m["buy/manifest.json"].Data), `"processes"`, `"app": "app.json", "processes"`, 1))
	put("buy/starter.json", `{"key":"buy","order":2,"title":{"th":"จัดซื้อ","en":"Buying"},"about":{"th":"ขอซื้อ","en":"Ask to buy"},"version":"1.2.0"}`)
	roles := []string{}
	for _, r := range []string{"requester", "reviewer", "approver", "procurement", "finance"} {
		roles = append(roles, `{"key":"`+r+`","name":{"th":"`+r+`"},"roles":["`+r+`"]}`)
	}
	put("buy/app.json", `{"key":"buy","content":{"name":{"th":"จัดซื้อ"},"roles":[`+strings.Join(roles, ",")+`],
		"parts":[{"process":"purchase-request","prefix":"BUY","rules":[{"role":"requester","create":true},{"role":"approver","see":"all"}]},{"process":"purchase-request-urgent","prefix":"URG","rules":[{"role":"requester","create":true}]}],
		"menu":[{"key":"w","label":"งาน","kind":"work"}],"notice":{"title":"ประกาศ","body":"ประกาศ"}}}`)

	put("memo/starter.json", `{"key":"memo","order":1,"title":{"th":"บันทึก","en":"Memos"},"about":{"th":"เขียนบันทึก","en":"Write memos"},"builtIn":{"th":"ข่าว","en":"News"},"notes":{"th":"-","en":"-"},"version":"1.0.0"}`)
	put("memo/manifest.json", `{"name":"Memo","version":"1.0.0","app":"app.json","processes":[{"key":"memo-note","name":"บันทึก","numberPrefix":"MEMO","bpmn":"flows/memo-note.bpmn"}],
		"forms":["forms/*.json"],"screens":["screens/*.json"],"dashboards":["dashboards/*.json"]}`)
	put("memo/flows/memo-note.bpmn", memoFlow)
	put("memo/forms/memo-form.json", `{"key":"memo-form","name":"บันทึก","schema":{"fields":[{"key":"about","label":"เรื่อง","type":"text"}]}}`)
	put("memo/screens/memo-start.json", `{"key":"memo-start","name":"เริ่ม","kind":"page","layout":{"rows":[{"cols":[{"width":12,"widget":"dashboard","ref":"memo-figures"}]}]}}`)
	put("memo/dashboards/memo-figures.json", `{"id":"memo-figures","name":"ภาพรวม","widgets":[]}`)
	put("memo/app.json", `{"key":"memo","content":{"name":{"th":"บันทึก"},"roles":[{"key":"writer","name":{"th":"requester"}}],
		"parts":[{"process":"memo-note","prefix":"MEMO","rules":[{"role":"writer","see":"all","manage":true},{"role":"*","create":true}],"public":{"title":"บันทึก","intro":"เขียน"}}],
		"menu":[{"key":"h","label":"หน้าแรก","kind":"page","ref":"memo-start"},{"key":"n","label":"เขียน","kind":"new","ref":"memo-note"}],"site":{"on":true,"title":"บันทึก [ชื่อหน่วยงาน]","accounts":"none"},"notice":{"title":"ประกาศ","body":"ประกาศ"}}}`)
	return m
}

type modOrg struct {
	t   *testing.T
	s   *app.Service
	ctx context.Context
	key string
	adm app.Actor
}

var platformRoot = app.Actor{ID: "root@example.org", Roles: []string{app.RoleAdmin}}

func newKey() string { return "t" + strings.ToLower(strings.ReplaceAll(id.New(), "-", ""))[:20] }

func platform(t *testing.T) *app.Service {
	s := app.New(newStore(t), nil, []byte("x"))
	s.PlatformAdmins = []string{platformRoot.ID}
	return s
}

func newOrg(t *testing.T, s *app.Service, shelf *starters.Shelf, keys ...string) (*modOrg, *app.NewTenantResult) {
	t.Helper()
	ms, err := shelf.Modules(keys)
	if err != nil {
		t.Fatal(err)
	}
	k := newKey()
	r, err := s.CreateTenant(context.Background(), platformRoot, store.TenantDef{Key: k, Name: "Acme", AdminEmail: "a@acme.test"}, ms...)
	if err != nil {
		t.Fatal(err)
	}
	o := &modOrg{t: t, s: s, ctx: store.WithTenant(context.Background(), k), key: k}
	u, err := s.S.GetUser(o.ctx, "a@acme.test")
	if err != nil {
		t.Fatal(err)
	}
	o.adm = s.ExpandActor(o.ctx, app.Actor{ID: u.ID, Name: u.Name, Roles: u.Roles})
	return o, r
}

func (o *modOrg) as(id string, roles ...string) app.Actor {
	if err := o.s.S.PutUser(o.ctx, &store.UserProfile{ID: id, Name: id, Roles: roles, Active: true}); err != nil {
		o.t.Fatal(err)
	}
	return o.s.ExpandActor(o.ctx, app.Actor{ID: id, Roles: roles})
}

func (o *modOrg) open(by app.Actor, appKey, process string) *store.Case {
	o.t.Helper()
	ctx, err := o.s.EnterApp(o.ctx, by, appKey, false)
	if err != nil {
		o.t.Fatal(err)
	}
	c, err := o.s.StartCase(ctx, by, app.StartInput{ProcessKey: process, Title: "x"})
	if err != nil {
		o.t.Fatal(err)
	}
	return c
}

func (o *modOrg) empty() {
	o.t.Helper()
	ps, _ := o.s.S.ListProcesses(o.ctx)
	as, _ := o.s.S.ListApps(o.ctx)
	fs, _ := o.s.S.ListForms(o.ctx)
	ds, _ := o.s.S.ListDashboards(o.ctx)
	if len(ps)+len(as)+len(fs)+len(ds) > 0 || len(o.s.RoleTitles(o.ctx)) > 0 {
		o.t.Fatalf("something is there: %d case types, %d apps, %d forms, %d dashboards, roles %v", len(ps), len(as), len(fs), len(ds), o.s.RoleTitles(o.ctx))
	}
}

// An organisation created with two modules can work at once, and nobody else
// sees anything of it.
func TestOrganisationBeginsWithModules(t *testing.T) {
	s, shelf := platform(t), starters.New(moduleFolders(t))
	if l := shelf.List(); len(l) != 2 || l[0].Key != "memo" || l[0].Problem+l[1].Problem != "" || l[1].Contents.CaseTypes != 2 || l[1].Contents.Forms != 11 || l[0].Contents.Dashboards != 1 || l[0].App != "memo" {
		t.Fatalf("%+v", l)
	}
	o, r := newOrg(t, s, shelf, "buy", "memo", "buy")
	if len(r.Modules) != 2 || r.Modules[1].App != "buy" || r.Modules[1].Release != 1 || len(r.Modules[1].CaseTypes) != 2 || !r.Modules[0].Everyone || r.Modules[1].Everyone {
		t.Fatalf("%+v", r.Modules)
	}
	// nothing is open to the public before the organisation says so itself
	x, _ := s.S.GetApp(o.ctx, "memo")
	if rel, err := s.S.GetAppRelease(o.ctx, "memo", 1); err != nil || rel.Status != "live" || rel.Content.Site != nil || rel.Content.Parts[0].Public != nil || x.Draft.Site == nil || x.Draft.Parts[0].Public == nil || !r.Modules[0].Site || r.Modules[1].Site {
		t.Fatalf("the site: %+v %v", rel, err)
	}
	if n := s.RoleTitles(o.ctx)["requester"].Th; n != "requester (จัดซื้อ)" { // the writer of memos has that name already
		t.Fatalf("the role is called %q", n)
	}
	amy, any := o.as("amy", "requester"), o.as("any")
	c := o.open(amy, "buy", "purchase-request")
	if c.App != "buy" || !strings.HasPrefix(c.Number, "BUY-") || len(inbox(t, s, o.ctx, amy, c.ID)) != 1 {
		t.Fatalf("%+v", c)
	}
	if _, err := s.EnterApp(o.ctx, any, "buy", false); !errors.Is(err, app.ErrForbidden) {
		t.Fatalf("somebody without the role is in: %v", err)
	}
	m := o.open(any, "memo", "memo-note")
	if ws := inbox(t, s, o.ctx, o.as("wil", "writer"), m.ID); len(ws) != 1 || ws[0].Role != "a:memo:writer" {
		t.Fatalf("%+v", ws)
	}
	ps, _ := s.S.ListProcesses(o.ctx)
	for _, p := range ps {
		if v, err := s.ResolveVersion(o.ctx, p.Key, 0); err != nil || v.CreatedBy != o.adm.ID || v.ApprovedBy != "system:new-organisation" {
			t.Fatalf("%s: %+v %v", p.Key, v, err)
		}
	}
	// the trail says what was done and who chose it, here and at the platform
	as, _ := s.S.SearchAudit(o.ctx, store.AuditQuery{Ref: "buy", Action: "module.begin", Limit: 9})
	if len(as) != 1 || as[0].Data["chosenBy"] != platformRoot.ID || as[0].Data["version"] != "1.2.0" {
		t.Fatalf("%+v", as)
	}
	if as, _ = s.S.SearchAudit(context.Background(), store.AuditQuery{Ref: o.key, Action: "tenant.create", Limit: 9}); len(as) != 1 || !strings.Contains(str(as[0].Data["modules"]), "buy 1.2.0") {
		t.Fatalf("%+v", as)
	}

	other, r := newOrg(t, s, shelf)
	if other.empty(); len(r.Modules) != 0 {
		t.Fatalf("%+v", r.Modules)
	}
	if _, err := s.ViewCase(other.ctx, other.adm, c.ID); err == nil {
		t.Fatal("another organisation opens the case")
	}
	home := &modOrg{t: t, s: s, ctx: context.Background()}
	home.empty()

	// the way that needs no second person is closed now
	ms, _ := shelf.Modules([]string{"memo"})
	if _, err := s.CreateTenant(context.Background(), platformRoot, store.TenantDef{Key: other.key, Name: "Acme", AdminEmail: "a@acme.test"}, ms...); !errors.Is(err, app.ErrConflict) {
		t.Fatalf("a living organisation was created again: %v", err)
	}
	other.empty()
}

func str(v any) string { b, _ := json.Marshal(v); return string(b) }

// A module that cannot be used leaves nothing, not even the organisation.
func TestFailingModuleLeavesNothing(t *testing.T) {
	s, m := platform(t), moduleFolders(t)
	bad := string(m["memo/app.json"].Data)
	m["memo/app.json"] = &fstest.MapFile{Data: []byte(strings.Replace(bad, `"ref":"memo-start"`, `"ref":"memo-gone"`, 1))}
	m["memo/starter.json"].Data = []byte(strings.Replace(string(m["memo/starter.json"].Data), `"order":1`, `"order":3`, 1)) // after the one that works
	m["torn/starter.json"] = &fstest.MapFile{Data: []byte(`{"key":"torn","title":{"th":"ขาด"},"version":"1"}`)}
	shelf := starters.New(m)
	if _, err := shelf.Modules([]string{"torn"}); !errors.Is(err, app.ErrInvalid) || !strings.Contains(err.Error(), "torn") {
		t.Fatal(err)
	}
	if _, err := shelf.Modules([]string{"../app"}); !errors.Is(err, app.ErrInvalid) {
		t.Fatal(err)
	}
	ms, err := shelf.Modules([]string{"buy", "memo"})
	if err != nil {
		t.Fatal(err)
	}
	key := newKey()
	def := store.TenantDef{Key: key, Name: "Acme", AdminEmail: "a@acme.test"}
	_, err = s.CreateTenant(context.Background(), platformRoot, def, ms...)
	if !errors.Is(err, app.ErrInvalid) || !strings.Contains(err.Error(), "บันทึก") || !strings.Contains(err.Error(), "menu-broken") {
		t.Fatalf("the message: %v", err)
	}
	o := &modOrg{t: t, s: s, ctx: store.WithTenant(context.Background(), key)}
	us, _ := s.S.ListUsers(o.ctx)
	as, _ := s.S.SearchAudit(context.Background(), store.AuditQuery{Ref: key, Action: "tenant.create", Limit: 9})
	if s.TenantActive(context.Background(), key) || len(us) != 0 || len(as) != 0 {
		t.Fatalf("the organisation is there: %d people, %d entries", len(us), len(as))
	}
	o.empty()
	if ms, err = shelf.Modules([]string{"buy"}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.CreateTenant(context.Background(), platformRoot, def, ms...); err != nil { // the address is free
		t.Fatal(err)
	}
	if _, err := s.CreateTenant(context.Background(), admin, store.TenantDef{Key: newKey(), Name: "N", AdminEmail: "a@acme.test"}, ms...); !errors.Is(err, app.ErrForbidden) {
		t.Fatalf("not a platform administrator: %v", err)
	}
}

// In a living organisation a module comes as drafts, which its people publish.
func TestModuleAddedLaterIsADraft(t *testing.T) {
	s, shelf := platform(t), starters.New(moduleFolders(t))
	o, _ := newOrg(t, s, shelf)
	clerk := o.as("clerk", "requester")
	if _, err := shelf.State(o.ctx, s, clerk); !errors.Is(err, app.ErrForbidden) {
		t.Fatal(err)
	}
	if _, err := shelf.Add(o.ctx, s, clerk, "buy", false); !errors.Is(err, app.ErrForbidden) {
		t.Fatal(err)
	}
	a, err := shelf.Add(o.ctx, s, o.adm, "buy", false)
	if err != nil || a.App != "buy" || len(a.CaseTypes) != 2 {
		t.Fatalf("%+v %v", a, err)
	}
	if x := a.IDs["app"]["buy"]; !id.Valid(x) || x != s.ID(o.ctx, store.KindApp, "buy") || a.IDs["process"]["purchase-request"] != s.ID(o.ctx, store.KindProcess, "purchase-request") {
		t.Fatalf("%v", a.IDs)
	}
	draft := func(n int) {
		t.Helper()
		vs, _ := s.S.ListVersions(o.ctx, "purchase-request")
		x, _ := s.S.GetApp(o.ctx, "buy")
		if len(vs) != n || vs[0].Status != store.Draft || x == nil || x.Live != 0 || x.Status != "draft" {
			t.Fatalf("%d versions, %+v", len(vs), x)
		}
	}
	draft(1)
	st, err := shelf.State(o.ctx, s, o.adm)
	if err != nil || st[0].Here || !st[1].Here || st[1].Last == nil || st[1].Last.Version != "1.2.0" {
		t.Fatalf("%+v %v", st, err)
	}
	// once more: only when it is meant
	if _, err := shelf.Add(o.ctx, s, o.adm, "buy", false); !errors.Is(err, app.ErrConflict) || !strings.Contains(err.Error(), "Purchase request") {
		t.Fatal(err)
	}
	draft(1)
	if _, err := shelf.Add(o.ctx, s, o.adm, "buy", true); err != nil {
		t.Fatal(err)
	}
	draft(2)
	// publishing takes a second person
	x, _ := s.S.GetApp(o.ctx, "buy")
	if x, err = s.SaveApp(o.ctx, o.adm, "buy", app.AppEdit{Rev: x.Rev, Access: &store.AppAccess{Roles: []string{"requester"}}}); err != nil {
		t.Fatal(err)
	}
	for i := range x.Draft.Roles {
		x.Draft.Roles[i].Roles = []string{x.Draft.Roles[i].Key}
	}
	if _, err = s.SaveApp(o.ctx, o.adm, "buy", app.AppEdit{Rev: x.Rev, Draft: &x.Draft}); err != nil {
		t.Fatal(err)
	}
	r, err := s.RequestRelease(o.ctx, o.adm, "buy", "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.DecideRelease(o.ctx, o.adm, "buy", r.No, true, ""); !errors.Is(err, app.ErrForbidden) {
		t.Fatalf("one person did both: %v", err)
	}
	if _, err := s.DecideRelease(o.ctx, o.as("second", app.RoleApprover), "buy", r.No, true, ""); err != nil {
		t.Fatal(err)
	}
	o.open(o.as("clerk", "requester"), "buy", "purchase-request")
}

// What a module brought is changed like anything a builder made: the new
// words and the new step are what the next case gets, and the changed app
// goes to another organisation in a file.
func TestModuleIsChangedAsAnyApp(t *testing.T) {
	s, shelf := platform(t), starters.New(moduleFolders(t))
	o, _ := newOrg(t, s, shelf, "memo")
	wil, second := o.as("wil", "writer"), o.as("second", app.RoleApprover)
	label := func(c *store.Case) string {
		t.Helper()
		f, err := s.FormOf(o.ctx, c.VersionID, "memo-form")
		if err != nil {
			t.Fatal(err)
		}
		return str(f.Schema)
	}
	before := o.open(wil, "memo", "memo-note")

	f, err := s.S.GetForm(o.ctx, "memo-form")
	if err != nil {
		t.Fatal(err)
	}
	f.Schema = map[string]any{"fields": []any{map[string]any{"key": "about", "label": "หัวข้อใหม่", "type": "text"}}}
	if _, err := s.PutForm(o.ctx, o.adm, *f); err != nil {
		t.Fatal(err)
	}
	v, err := s.Clone(o.ctx, o.adm, before.VersionID, 0)
	if err != nil {
		t.Fatal(err)
	}
	flow := strings.Replace(memoFlow, `<endEvent id="e"/>`, `<userTask id="read" name="Read" cm:role="writer"/><endEvent id="e"/><sequenceFlow id="f3" sourceRef="read" targetRef="e"/>`, 1)
	flow = strings.Replace(flow, `sourceRef="write" targetRef="e"`, `sourceRef="write" targetRef="read"`, 1)
	if _, _, err := s.UpdateDraft(o.ctx, o.adm, v.ID, flow, 0, ""); err != nil {
		t.Fatal(err)
	}
	a, _ := s.S.GetApp(o.ctx, "memo")
	a.Draft.Parts[0].VersionID = v.ID
	a.Draft.Site, a.Draft.Parts[0].Public = nil, nil // this organisation wants no site
	if _, err := s.SaveApp(o.ctx, o.adm, "memo", app.AppEdit{Rev: a.Rev, Draft: &a.Draft}); err != nil {
		t.Fatal(err)
	}
	r, err := s.RequestRelease(o.ctx, o.adm, "memo", "")
	if err != nil {
		d, _ := s.AppDetail(o.ctx, o.adm, "memo")
		t.Fatalf("%v: %+v", err, d.Checks)
	}
	if _, err := s.DecideRelease(o.ctx, second, "memo", r.No, true, ""); err != nil {
		t.Fatal(err)
	}

	after := o.open(wil, "memo", "memo-note")
	if after.VersionID != v.ID || !strings.Contains(label(after), "หัวข้อใหม่") || strings.Contains(label(before), "หัวข้อใหม่") {
		t.Fatalf("the new case is on %s with %s", after.VersionID, label(after))
	}
	if c := do(t, s, o.ctx, wil, after.ID, "write", map[string]any{"about": "x"}); str(c.Instance.Status) != `"running"` || len(inbox(t, s, o.ctx, wil, c.ID)) != 1 {
		t.Fatalf("the added step does not wait: %s", str(c.Instance.Status))
	}
	if c := do(t, s, o.ctx, wil, before.ID, "write", map[string]any{"about": "x"}); str(c.Instance.Status) != `"completed"` {
		t.Fatalf("the earlier case is %s", str(c.Instance.Status))
	}

	data, name, err := s.ExportWholeApp(o.ctx, o.adm, "memo")
	if err != nil {
		t.Fatal(err)
	}
	b, err := importer.Parse(name, data, importer.Options{})
	if err != nil {
		t.Fatal(err)
	}
	to, _ := newOrg(t, s, shelf)
	if _, err := importer.Commit(to.ctx, s, to.adm, b, name); err != nil {
		t.Fatal(err)
	}
	f, err = s.S.GetForm(to.ctx, "memo-form")
	if err != nil || !strings.Contains(str(f.Schema), "หัวข้อใหม่") {
		t.Fatalf("%+v %v", f, err)
	}
	if x, err := s.S.GetApp(to.ctx, "memo"); err != nil || x.Live != 0 || len(x.Draft.Menu) != 2 {
		t.Fatalf("%+v %v", x, err)
	}
}

// Every module that comes with the server can be used at once, alone and with
// all the others, and its parts can be saved again by a builder.
func TestBaseModules(t *testing.T) {
	l := starters.Default.List()
	if len(l) == 0 {
		t.Skip("no module is there yet")
	}
	var all []string
	for _, in := range l {
		if in.Problem != "" {
			t.Errorf("%s: %s", in.Key, in.Problem)
			continue
		}
		all = append(all, in.Key)
		for n, x := range map[string]store.Text{"title": in.Title, "about": in.About, "builtIn": in.BuiltIn, "notes": in.Notes} {
			if x.Th == "" || x.En == "" {
				t.Errorf("%s: %s is not there in both languages", in.Key, n)
			}
		}
		b, err := starters.Default.Bundle(in.Key)
		if err != nil {
			t.Fatal(err)
		}
		keys := []string{}
		for _, p := range b.Processes {
			keys = append(keys, p.Key)
		}
		for _, p := range b.Forms {
			keys = append(keys, p.Key)
		}
		for _, p := range b.Screens {
			keys = append(keys, p.Key)
		}
		for _, p := range b.Dashboards {
			keys = append(keys, p.ID)
		}
		for _, p := range b.Reports {
			keys = append(keys, p.ID)
		}
		for _, k := range keys {
			if !strings.HasPrefix(k, in.Key+"-") && k != in.Key {
				t.Errorf("%s: the key %s could be that of somebody else", in.Key, k)
			}
		}
		t.Run(in.Key, func(t *testing.T) { useModules(t, in.Key) })
	}
	if len(all) > 1 {
		t.Run("all", func(t *testing.T) { useModules(t, all...) })
	}
}

func useModules(t *testing.T, keys ...string) {
	s := platform(t)
	o, r := newOrg(t, s, starters.Default, keys...)
	for _, m := range r.Modules {
		if m.App == "" {
			continue
		}
		a, err := s.S.GetApp(o.ctx, m.App)
		if err != nil {
			t.Fatal(err)
		}
		rel, err := s.S.GetAppRelease(o.ctx, m.App, a.Live)
		if err != nil {
			t.Fatal(err)
		}
		if rel.Content.Site != nil || slices.ContainsFunc(rel.Content.Parts, func(p store.AppPart) bool { return p.Public != nil }) {
			t.Errorf("%s is open to the public", m.App)
		}
		ctx, err := s.EnterApp(o.ctx, o.adm, m.App, false)
		if err != nil {
			t.Fatal(err)
		}
		// a person with a role that opens cases can do so
		for _, p := range rel.Content.Parts {
			i := slices.IndexFunc(p.Rules, func(r store.AppPartRule) bool { return r.Create })
			if i < 0 {
				continue
			}
			var roles []string
			if k := slices.IndexFunc(rel.Content.Roles, func(r store.AppRole) bool { return r.Key == p.Rules[i].Role }); k >= 0 {
				roles = rel.Content.Roles[k].Roles
			}
			who := o.as("p-"+p.Process, roles...)
			if c := o.open(who, m.App, p.Process); c.App != m.App {
				t.Errorf("%s of %s is in %q", p.Process, m.App, c.App)
			}
		}
		for _, d := range rel.Content.Dashboards {
			for _, w := range d.Widgets {
				if _, err := s.Query(ctx, o.adm, w, app.DashFilter{Days: 365, Where: d.Where, Process: d.Process}); err != nil {
					t.Errorf("%s, %s: %v", d.Name, w.Title, err)
				}
			}
		}
	}
	ds, _ := s.S.ListDashboards(o.ctx)
	for _, d := range ds {
		if _, err := s.SaveDashboard(o.ctx, o.adm, d); err != nil {
			t.Errorf("dashboard %s: %v", d.Name, err)
		}
	}
	ps, _ := s.S.ListScreens(o.ctx)
	for _, p := range ps {
		if _, err := s.SaveScreen(o.ctx, o.adm, *p); err != nil {
			t.Errorf("page %s: %v", p.Name, err)
		}
	}
	// the changed app travels
	for _, m := range r.Modules {
		if m.App == "" {
			continue
		}
		data, name, err := s.ExportWholeApp(o.ctx, o.adm, m.App)
		if err != nil {
			t.Fatal(err)
		}
		b, err := importer.Parse(name, data, importer.Options{})
		if err != nil {
			t.Fatal(err)
		}
		to, _ := newOrg(t, s, starters.Default)
		if _, err := importer.Commit(to.ctx, s, to.adm, b, name); err != nil {
			t.Errorf("%s cannot be imported again: %v", m.App, err)
		}
	}
}
