package app_test

import (
	"errors"
	"testing"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/app"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/importer"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
)

var planEditor = app.Actor{ID: "edi", Roles: []string{"planner"}}

func planSetup(t *testing.T) (*dashRun, *app.Plan) {
	r := reportSetup(t)
	p, err := r.s.SavePlan(r.ctx, reportMaker, app.Plan{Name: "ปฏิทินงบประมาณ", Edit: []string{"planner"}, Read: []string{"reader"}, Groups: []app.PlanGroup{{Key: "g1", Name: "จัดทำคำขอ"}}})
	if err != nil {
		t.Fatal(err)
	}
	return r, p
}

func TestActivityCalendar(t *testing.T) {
	r, p := planSetup(t)
	add := func(title, from, to string) *app.Activity {
		a, err := r.s.SaveActivity(r.ctx, planEditor, p.ID, app.Activity{Title: title, From: from, To: to, Group: "g1", Org: "a", Process: "bud"})
		if err != nil {
			t.Fatal(err)
		}
		return a
	}
	a := add("ส่งคำขอ", "2028-02-29", "2028-02-29")
	b := add("ประชุม", "2026-12-20", "") // today
	add("ผ่านแล้ว", "2026-10-01", "2026-10-02")
	for what, bad := range map[string]app.Activity{"no name": {From: "2026-01-01"}, "no day": {Title: "x"}, "ends early": {Title: "x", From: "2026-02-02", To: "2026-02-01"},
		"group": {Title: "x", From: "2026-02-02", Group: "no"}, "org": {Title: "x", From: "2026-02-02", Org: "no"}, "type": {Title: "x", From: "2026-02-02", Process: "no"}, "status": {Title: "x", From: "2026-02-02", Status: "no"}} {
		if _, err := r.s.SaveActivity(r.ctx, planEditor, p.ID, bad); !errors.Is(err, app.ErrInvalid) {
			t.Errorf("%s: %v", what, err)
		}
	}
	if next, err := r.s.NextActivities(r.ctx, app.Actor{ID: "rea", Roles: []string{"reader"}}, "", 5); err != nil || len(next) != 2 || next[0].ID != b.ID {
		t.Fatalf("%+v %v", next, err)
	}
	// somebody else saved it first
	old := *b
	b.Status = "done"
	if b, _ = r.s.SaveActivity(r.ctx, planEditor, p.ID, *b); b.Rev != 2 {
		t.Fatalf("%+v", b)
	}
	if _, err := r.s.SaveActivity(r.ctx, reportMaker, p.ID, old); !errors.Is(err, app.ErrConflict) {
		t.Fatalf("%v", err)
	}
	// next year: once, without what was done
	if n, err := r.s.CopyYear(r.ctx, planEditor, p.ID, 2028); err != nil || n != 1 {
		t.Fatalf("%d %v", n, err)
	}
	if _, err := r.s.CopyYear(r.ctx, planEditor, p.ID, 2028); !errors.Is(err, app.ErrInvalid) {
		t.Fatalf("copied twice: %v", err)
	}
	as, err := r.s.Activities(r.ctx, planEditor, p.ID)
	if err != nil || len(as) != 4 || as[3].From != "2029-02-28" || as[3].Copied != a.ID || as[3].Org != "a" {
		t.Fatalf("%+v %v", as[len(as)-1], err)
	}
}

func TestActivityCalendarRights(t *testing.T) {
	r, p := planSetup(t)
	f, err := r.s.UploadFile(r.ctx, planEditor, "", "a.txt", []byte("hello"))
	if err != nil {
		t.Fatal(err)
	}
	a, err := r.s.SaveActivity(r.ctx, planEditor, p.ID, app.Activity{Title: "x", From: "2026-12-01", Files: []store.FileRef{{ID: f.ID, Name: f.Name}}})
	if err != nil {
		t.Fatal(err)
	}
	reader, other := app.Actor{ID: "rea", Roles: []string{"reader"}}, app.Actor{ID: "oth", Roles: []string{"x"}}
	if _, _, err := r.s.OpenFile(r.ctx, reader, f.ID, "", "download", ""); err != nil {
		t.Fatal(err)
	}
	for what, err := range map[string]error{
		"edit":   second(r.s.SaveActivity(r.ctx, reader, p.ID, app.Activity{Title: "y", From: "2026-12-01"})),
		"delete": r.s.DeleteActivity(r.ctx, reader, p.ID, a.ID),
		"copy":   second(r.s.CopyYear(r.ctx, reader, p.ID, 2027)),
		"import": second(r.s.ImportActivities(r.ctx, reader, p.ID, nil, true)),
		"manage": second(r.s.SavePlan(r.ctx, planEditor, *p)),
		"remove": r.s.DeletePlan(r.ctx, planEditor, p.ID),
		"new":    second(r.s.SavePlan(r.ctx, planEditor, app.Plan{Name: "z"})),
	} {
		if !errors.Is(err, app.ErrForbidden) {
			t.Errorf("%s: %v", what, err)
		}
	}
	_, _, opened := r.s.OpenFile(r.ctx, other, f.ID, "", "download", "")
	for what, err := range map[string]error{"see": second(r.s.Activities(r.ctx, other, p.ID)), "file": opened, "tenant": second(r.s.Activities(store.WithTenant(r.ctx, "other"), exportAdmin, p.ID))} {
		if !errors.Is(err, store.ErrNotFound) {
			t.Errorf("%s: %v", what, err)
		}
	}
	// the file goes with the activity
	a.Files = nil
	if _, err := r.s.SaveActivity(r.ctx, planEditor, p.ID, *a); err != nil {
		t.Fatal(err)
	}
	if _, _, err := r.s.OpenFile(r.ctx, reader, f.ID, "", "download", ""); !errors.Is(err, app.ErrForbidden) {
		t.Fatalf("%v", err)
	}
	if err := r.s.DeletePlan(r.ctx, reportMaker, p.ID); err != nil {
		t.Fatal(err)
	}
}

func TestActivitiesThroughExcel(t *testing.T) {
	r, p := planSetup(t)
	a, err := r.s.SaveActivity(r.ctx, planEditor, p.ID, app.Activity{Title: "ส่งคำขอ", From: "2026-12-01", To: "2028-02-29", Group: "g1", Org: "a", Status: "doing"})
	if err != nil {
		t.Fatal(err)
	}
	f, err := r.s.ActivitiesXLSX(r.ctx, planEditor, p.ID, 2027)
	if err != nil {
		t.Fatal(err)
	}
	rows, err := importer.Rows(f.Name, f.Data)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := r.s.ImportActivities(r.ctx, planEditor, p.ID, rows, true); err != nil || got.Same != 1 || got.Add+got.Change+len(got.Problems) != 0 {
		t.Fatalf("read back %+v %v", got, err)
	}
	last := len(rows) - 1
	rows[last][1] = "ส่งคำขอใหม่"
	rows = append(rows, []string{"", "อบรม", "", "1/2/2570", "2027-02-03", "กรม บี", "", ""})
	bad := append(rows[:len(rows):len(rows)], []string{"", "x", "ไม่มี", "1/2/2570"}, []string{"", "y", "", "soon"})
	if got, err := r.s.ImportActivities(r.ctx, planEditor, p.ID, bad, true); err != nil || len(got.Problems) != 2 {
		t.Fatalf("%+v %v", got, err)
	}
	if _, err := r.s.ImportActivities(r.ctx, planEditor, p.ID, bad, false); !errors.Is(err, app.ErrInvalid) {
		t.Fatalf("%v", err)
	}
	if got, err := r.s.ImportActivities(r.ctx, planEditor, p.ID, rows, false); err != nil || got.Add != 1 || got.Change != 1 {
		t.Fatalf("%+v %v", got, err)
	}
	as, _ := r.s.Activities(r.ctx, planEditor, p.ID)
	if len(as) != 2 || as[0].ID != a.ID || as[0].Title != "ส่งคำขอใหม่" || as[0].To != "2028-02-29" || as[1].Org != "b" || as[1].From != "2027-02-01" {
		t.Fatalf("%+v %+v", as[0], as[1])
	}
}
