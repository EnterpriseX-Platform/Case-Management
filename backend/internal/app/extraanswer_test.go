package app_test

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/app"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/importer"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
)

func fileValue(f *store.FileMeta) map[string]any {
	return map[string]any{"id": f.ID, "name": f.Name, "size": f.Size}
}

// history is the trail of a case as somebody sees it.
func (k *kit) history(by app.Actor, caseID string) string {
	k.t.Helper()
	c := k.get(caseID)
	_, fv := k.s.RedactVars(k.ctx, by, c, nil, "")
	return js(k.s.CaseAudit(k.ctx, by, c, fv, 200))
}

// The answer stays beside the case, and its questions and files keep the rules
// of their form.
func TestAnswerOfAnAddedTask(t *testing.T) {
	k, c, _ := legalCase(t, nil)
	w := k.task(officer, c.ID, app.ExtraIn{Ask: "Is she entitled?", FormKey: "opinion"})
	field := "extra:" + w.ID
	paper, err := k.s.UploadFor(k.ctx, wanda, c.ID, field, "paper.txt", []byte("a zebra"))
	k.ok(err)
	note, err := k.s.UploadFor(k.ctx, wanda, c.ID, field, "note.txt", []byte("a giraffe"))
	k.ok(err)
	if _, err := k.s.UploadFor(k.ctx, officer, c.ID, field, "mine.txt", []byte("x")); !errors.Is(err, app.ErrForbidden) {
		t.Fatalf("a file for the answer of somebody else: %v", err)
	}
	files := func(by app.Actor) string {
		t.Helper()
		fs, err := k.s.CaseFiles(k.ctx, by, c.ID, false)
		k.ok(err)
		var out []string
		for _, f := range fs {
			out = append(out, f.Name)
		}
		slices.Sort(out)
		return strings.Join(out, " ")
	}
	if a, b := files(officer), files(wanda); a != "" || b != "note.txt paper.txt" {
		t.Fatalf("before it is sent: %q %q", a, b)
	}
	other := k.start(clerk, "pay", nil)
	foreign, err := k.s.UploadFile(k.ctx, wanda, other.ID, "other.txt", []byte("x"))
	k.ok(err)
	_, err = k.s.Complete(k.ctx, wanda, w.ID, map[string]any{"_reply": "x", "_files": []any{fileValue(foreign)}})
	refusedAs(t, err, app.ErrInvalid, "a file of the answer does not belong to this case")
	k.ok(second(k.s.Complete(k.ctx, wanda, w.ID, map[string]any{"view": "She is", "secret": "hush", "code": "1234567890", "paper": []any{fileValue(paper)},
		"_reply": "See the note", "_files": []any{fileValue(note)}})))

	if x := js(k.vars(c.ID)); strings.Contains(x, "She is") || strings.Contains(x, "See the note") || strings.Contains(x, "hush") {
		t.Fatal("the answer went into the case", x)
	}
	shown := func(by app.Actor) app.ExtraRow {
		t.Helper()
		p, err := k.s.ExtraOf(k.ctx, by, c.ID)
		if err != nil || len(p.List) != 1 {
			t.Fatal(js(p), err)
		}
		return p.List[0]
	}
	r := shown(officer)
	if r.Reply != "See the note" || r.Data["view"] != "She is" || r.Data["code"] == nil || len(r.Files) != 1 || r.Files[0].Name != "note.txt" {
		t.Fatal(js(r))
	}
	for where, x := range map[string]string{"the task": js(r), "the history": k.history(officer, c.ID)} {
		for _, no := range []string{"hush", "1234567890", "paper.txt", paper.ID} {
			if strings.Contains(x, no) {
				t.Errorf("%s shows %s: %s", where, no, x)
			}
		}
		if !strings.Contains(x, "She is") || !strings.Contains(x, "See the note") {
			t.Errorf("%s does not show the answer: %s", where, x)
		}
	}
	if r = shown(wanda); r.Data["secret"] != "hush" || r.Data["code"] != "1234567890" || r.Data["paper"] == nil {
		t.Fatal(js(r))
	}
	if a, b, x := files(officer), files(wanda), files(clerk); a != "note.txt" || b != "note.txt paper.txt" || x != "" {
		t.Fatalf("officer %q, wanda %q, who asked %q", a, b, x)
	}
	for _, x := range []struct {
		by   app.Actor
		file *store.FileMeta
		word string
		may  bool
	}{{officer, paper, "zebra", false}, {officer, note, "giraffe", true}, {wanda, paper, "zebra", true}, {clerk, paper, "zebra", false}, {clerk, note, "giraffe", false}} {
		for _, mode := range []string{"preview", "download"} {
			_, _, err := k.s.OpenFile(k.ctx, x.by, x.file.ID, c.ID, mode, "")
			if x.may && err != nil || !x.may && !errors.Is(err, app.ErrForbidden) {
				t.Errorf("%s, %s of %s: %v", x.by.ID, mode, x.file.Name, err)
			}
		}
		found, err := k.s.Search(k.ctx, x.by, app.SearchInput{Q: x.word})
		if err != nil || (len(found) == 1) != x.may {
			t.Errorf("%s looks for %s: %d %v", x.by.ID, x.word, len(found), err)
		}
	}
}

// Who asked for a case learns of the tasks beside it only when they are meant
// to, wherever work is named.
func TestWhoAskedIsNotShownWhatTheOfficeAsks(t *testing.T) {
	for _, open := range []bool{false, true} {
		k, c, _ := legalCase(t, nil)
		says := func(by app.Actor) string {
			t.Helper()
			x := k.get(c.ID)
			_, fv := k.s.RedactVars(k.ctx, by, x, nil, "")
			rows, err := k.s.CaseRows(k.ctx, by, []*store.Case{x})
			k.ok(err)
			page, err := k.s.ExtraOf(k.ctx, by, c.ID)
			k.ok(err)
			es, err := k.s.EventsFor(k.ctx, by, x, fv)
			k.ok(err)
			sheet, _, err := k.s.CaseList(k.ctx, by, app.CaseListFilter{Columns: []string{"number", "assignee", "dueAt"}})
			k.ok(err)
			lst, err := k.s.CaseTable(k.ctx, by, app.ListAsk{WorkView: list("number step assignee dueAt")})
			k.ok(err)
			paper, err := k.s.CasePrint(k.ctx, by, c.ID)
			k.ok(err)
			return strings.Join([]string{js(rows[0].Now), js(page.List), js(es), js(sheet), js(lst), js(paper), k.history(by, c.ID)}, "\n")
		}
		check := func(when string) {
			t.Helper()
			for _, by := range []app.Actor{officer, clerk} {
				x := says(by)
				for _, word := range []string{"Legal opinion", "wanda"} {
					if want := by.ID == officer.ID || open; strings.Contains(x, word) != want {
						t.Errorf("open %v, %s: %s reads %q: %v\n%s", open, when, by.ID, word, !want, x)
					}
				}
			}
			ns, err := k.s.S.ListNotifications(k.ctx, clerk.ID, 100)
			if k.ok(err); strings.Contains(js(ns), "Legal opinion") {
				t.Errorf("%s: who asked was told of it", when)
			}
		}
		w := k.task(officer, c.ID, app.ExtraIn{Ask: "Is she entitled?", Open: open})
		check("asked")
		if no, err := k.s.Unknown(k.ctx, clerk, k.get(c.ID)); err != nil || no[w.ID] == open {
			t.Fatal(no, err)
		}
		if _, _, can, _, err := k.s.OpenWork(k.ctx, clerk, w.ID); errors.Is(err, app.ErrForbidden) == open || can {
			t.Errorf("open %v: %v %v", open, can, err)
		}
		k.ok(second(k.s.Complete(k.ctx, wanda, w.ID, map[string]any{"_reply": "She is"})))
		check("answered")
		if x := says(clerk); strings.Contains(x, "She is") != open {
			t.Errorf("open %v: the answer\n%s", open, x)
		}
		w = k.task(officer, c.ID, app.ExtraIn{Open: open})
		k.ok(second(k.s.BackExtra(k.ctx, officer, w.ID, "wrong question")))
		check("taken back")
		if x := says(clerk); strings.Contains(x, "wrong question") != open {
			t.Errorf("open %v: the reason\n%s", open, x)
		}
	}
}

// Who asked for the case can be asked something: they answer with a file, and
// what they handed in stays as it is.
func TestATaskForWhoAsked(t *testing.T) {
	k, _, _ := legalCase(t, nil)
	c := k.start(clerk, "pay", nil)
	plan, err := k.s.UploadFile(k.ctx, clerk, c.ID, "plan.txt", []byte("one"))
	k.ok(err)
	k.must(clerk, c.ID, "ask", map[string]any{"title": "Servers"})
	w := k.task(officer, c.ID, app.ExtraIn{Title: "Your address", Who: app.ExtraTo{User: "c1"}})
	f, err := k.s.UploadFor(k.ctx, clerk, c.ID, "extra:"+w.ID, "address.txt", []byte("Main street"))
	k.ok(err)
	if _, err := k.s.UploadVersion(k.ctx, clerk, plan.ID, "plan.txt", []byte("two")); !errors.Is(err, app.ErrForbidden) {
		t.Fatalf("replaced under the eyes of the officer: %v", err)
	}
	k.ok(second(k.s.Complete(k.ctx, clerk, w.ID, map[string]any{"_files": []any{fileValue(f)}})))
	for _, by := range []app.Actor{clerk, officer} {
		if p, err := k.s.ExtraOf(k.ctx, by, c.ID); err != nil || len(p.List) != 1 || len(p.List[0].Files) != 1 {
			t.Fatal(by.ID, js(p), err)
		}
	}
	if _, err := k.s.UploadFor(k.ctx, clerk, c.ID, "extra:"+w.ID, "more.txt", []byte("x")); !errors.Is(err, app.ErrForbidden) {
		t.Fatalf("after it was sent: %v", err)
	}
}

// An answer to a task gives no right to the letters of the case.
func TestAnAnswerGivesNoRightToLetters(t *testing.T) {
	k, c, _ := legalCase(t, func(m *store.CaseModel) {
		m.Letters = []store.Letter{{Key: "note", Name: "Note", Body: "{{title}}"}}
	})
	w := k.task(officer, c.ID, app.ExtraIn{})
	for range 2 {
		if _, err := k.s.IssueLetter(k.ctx, wanda, c.ID, "note"); !errors.Is(err, app.ErrForbidden) {
			t.Fatalf("task %s: %v", w.Status, err)
		}
		if w, _ = k.s.S.GetWork(k.ctx, w.ID); w.Status != store.WorkDone {
			k.ok(second(k.s.Complete(k.ctx, wanda, w.ID, map[string]any{"_reply": "She is"})))
		}
	}
	k.ok(second(k.s.IssueLetter(k.ctx, officer, c.ID, "note")))
}

func TestDestroyingReachesAddedTasks(t *testing.T) {
	k, c, _ := legalCase(t, nil)
	w := k.task(officer, c.ID, app.ExtraIn{Ask: "Is she entitled?", FormKey: "opinion"})
	f, err := k.s.UploadFor(k.ctx, wanda, c.ID, "extra:"+w.ID, "note.txt", []byte("a giraffe"))
	k.ok(err)
	k.ok(second(k.s.Complete(k.ctx, wanda, w.ID, map[string]any{"view": "She is", "_reply": "See the note", "_files": []any{fileValue(f)}})))
	k.ok(second(k.s.BackExtra(k.ctx, officer, k.task(officer, c.ID, app.ExtraIn{Title: "A visit"}).ID, "wrong question")))
	raw := func() string {
		t.Helper()
		as, err := k.s.S.ListAudit(k.ctx, c.ID, 0)
		k.ok(err)
		ws, err := k.s.S.ListWork(k.ctx, store.WorkFilter{CaseID: c.ID})
		k.ok(err)
		out := js(as) + js(ws)
		for _, u := range []string{"officer1", "wanda"} {
			ns, err := k.s.S.ListNotifications(k.ctx, u, 100)
			k.ok(err)
			out += js(ns)
		}
		return out
	}
	if x := k.history(officer, c.ID); !strings.Contains(x, "See the note") || !strings.Contains(x, "wrong question") {
		t.Fatal("the trail does not say what happened", x)
	}
	if x := js(k.did(c.ID, "extra.done")); strings.Contains(x, "She is") || strings.Contains(x, "See the note") || strings.Contains(x, "Legal opinion") {
		t.Fatal("the trail keeps the words open", x)
	}
	k.must(officer, c.ID, "look", map[string]any{"look_approved": true})
	d, err := k.s.AskDestruction(k.ctx, sysAdmin, "", []string{c.ID}, "time is up", "")
	k.ok(err)
	d, err = k.s.DecideDestruction(k.ctx, app.Actor{ID: "second", Roles: []string{app.RoleAdmin}}, d.ID, true, "")
	if err != nil || d.Cases[0].State != "done" || d.Cases[0].Files != 1 {
		t.Fatal(js(d), err)
	}
	all := raw() + k.history(sysAdmin, c.ID)
	for _, no := range []string{"Legal opinion", "entitled", "She is", "See the note", "A visit", "wrong question"} {
		if strings.Contains(all, no) {
			t.Errorf("%q still stands there", no)
		}
	}
	var a app.ExtraAnswer
	if err := k.s.S.GetDoc(k.ctx, "extraanswer", c.ID+"|"+w.ID, &a); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("the answer is still there: %v", err)
	}
	if p, err := k.s.ExtraOf(k.ctx, sysAdmin, c.ID); err != nil || len(p.List) != 2 {
		t.Errorf("%s %v", js(p), err)
	}
}

func TestChecksOfPreparedTasks(t *testing.T) {
	k := newKit(t, map[string][]string{"c1": {"clerk"}})
	k.form("signed", `[{"key":"points","label":"Points","type":"score","questions":[{"key":"q","label":"Q","options":[{"value":"1","label":"Yes","points":1},{"value":"0","label":"No","points":0}]}]}]`)
	codes := func(x *store.ExtraRules) string {
		t.Helper()
		v := k.draft("tasks", flow(`<userTask id="a" cm:role="clerk"/>`), &store.CaseModel{Extra: x})
		ps, err := k.s.VersionProblems(k.ctx, designer, v.ID)
		k.ok(err)
		var out []string
		for _, p := range ps {
			out = append(out, p.Level+" "+p.Code)
		}
		slices.Sort(out)
		return strings.Join(out, ", ")
	}
	one := func(who store.ExtraWho, form string) *store.ExtraRules {
		return &store.ExtraRules{Templates: []store.ExtraTemplate{{Key: "legal", Title: "Opinion", Who: who, FormKey: form}}}
	}
	for want, x := range map[string]*store.ExtraRules{
		"":                        {Free: true},
		"warning extra-nobody":    {},
		"warning role-empty":      one(store.ExtraWho{Kind: "role", Value: "sailor"}, ""),
		"error extra-form-none":   one(store.ExtraWho{Kind: "ask"}, "nowhere"),
		"error extra-form-kind":   one(store.ExtraWho{Kind: "ask"}, "signed"),
		"error extra-form-none, ": {Free: true, Forms: []string{"nowhere"}},
	} {
		if got := codes(x); got != strings.TrimSuffix(want, ", ") {
			t.Errorf("%s: want %q, got %q", js(x), want, got)
		}
	}
}

// Two versions of a case type travel in one pack, each with the form its tasks
// were answered with.
func TestTasksTravelWithTheirForms(t *testing.T) {
	r := &appRun{wm: wmSetup(t, store.Binding{}), t: t}
	s, ctx := r.s, r.ctx
	form := func(key string, fields ...any) {
		t.Helper()
		must(t, second(s.PutForm(ctx, designer, store.Form{Key: key, Name: key, Schema: map[string]any{"fields": fields}})))
	}
	form("start", map[string]any{"key": "kind", "label": "Kind", "type": "select", "options": []any{map[string]any{"value": "new", "label": "New"}, map[string]any{"value": "goon", "label": "Goes on"}}})
	must(t, second(s.CreateProcess(ctx, designer, store.ProcessDef{Key: "req", Name: "Req"})))
	var v []*store.Version
	for i, field := range []string{"first", "then"} {
		form("opinion", map[string]any{"key": field, "label": field, "type": "text"})
		x, _, err := s.CreateDraft(ctx, designer, "req", strings.Replace(askFlow, `cm:assignee="${initiator}"`, `cm:assignee="${initiator}" cm:form="start"`, 1), "", 0)
		must(t, err)
		must(t, second(s.PutModel(ctx, designer, x.ID, &app.CaseModel{Extra: &store.ExtraRules{Forms: []string{"opinion"}, Templates: []store.ExtraTemplate{{Key: "legal", Title: "Opinion", Who: store.ExtraWho{Kind: "ask"}, FormKey: "opinion"}}}})))
		if i == 0 {
			publish(t, s, ctx, x.ID)
		}
		v = append(v, x)
	}
	c := content("requests", v[0].ID, "a-staff", "RQ")
	c.Parts[0].Process = "req"
	c.Parts[0].Pick = &store.PartPick{On: true, Kind: "kind", Rules: []store.PickRule{{Value: "goon", VersionID: v[1].ID}}}
	c.Menu[1].Ref = "req"
	a, err := s.CreateApp(ctx, designer, "requests", store.Text{Th: "requests"})
	must(t, err)
	must(t, second(s.SaveApp(ctx, designer, "requests", app.AppEdit{Rev: a.Rev, Draft: c, Access: &store.AppAccess{Roles: []string{"a-staff"}}})))
	r.release("requests")

	data, name, err := s.ExportWholeApp(ctx, designer, "requests")
	must(t, err)
	b, err := importer.Parse(name, data, importer.Options{})
	must(t, err)
	to := app.New(newStore(t), nil, []byte("x"))
	must(t, second(importer.Commit(ctx, to, designer, b, name)))
	d, err := to.AppDetail(ctx, designer, "requests")
	must(t, err)
	var keys, asks []string
	for _, x := range d.Draft.Parts[0].Each() {
		y, err := to.S.GetVersion(ctx, x.VersionID)
		must(t, err)
		if y.Model == nil || y.Model.Extra == nil || len(y.Model.Extra.Templates) != 1 || len(y.Model.Extra.Forms) != 1 || y.Model.Extra.Forms[0] != y.Model.Extra.Templates[0].FormKey {
			t.Fatal(js(y.Model))
		}
		key := y.Model.Extra.Forms[0]
		f, err := to.FormOf(ctx, y.ID, key)
		must(t, err)
		fs, _ := f.Schema["fields"].([]any)
		if len(fs) != 1 {
			t.Fatal(js(f))
		}
		m, _ := fs[0].(map[string]any)
		field, _ := m["key"].(string)
		keys, asks = append(keys, key), append(asks, field)
	}
	slices.Sort(asks)
	if len(keys) != 2 || keys[0] == keys[1] || !slices.Equal(asks, []string{"first", "then"}) {
		t.Fatalf("forms %v ask %v", keys, asks)
	}
}

// A file named in a draft goes into the case, but not one of an added task:
// until the answer is there, nobody could say whom it is hidden from.
func TestADraftOfAnAddedTaskShowsNoFile(t *testing.T) {
	k, c, _ := legalCase(t, nil)
	w := k.task(officer, c.ID, app.ExtraIn{Ask: "Is she entitled?"})
	loose, err := k.s.UploadFile(k.ctx, wanda, "", "loose.txt", []byte("a zebra"))
	k.ok(err)
	answer := map[string]any{"_reply": "See the file", "_files": []any{fileValue(loose)}}
	k.ok(second(k.s.SaveDraft(k.ctx, wanda, w.ID, answer)))
	for _, by := range []app.Actor{clerk, officer} {
		fs, err := k.s.CaseFiles(k.ctx, by, c.ID, false)
		k.ok(err)
		if len(fs) != 0 {
			t.Fatalf("%s sees %s before the answer is sent", by.ID, fs[0].Name)
		}
	}
	k.ok(second(k.s.Complete(k.ctx, wanda, w.ID, answer)))
}
