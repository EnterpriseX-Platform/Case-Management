package app_test

import (
	"archive/zip"
	"bytes"
	"errors"
	"strings"
	"testing"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/app"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
	"github.com/xuri/excelize/v2"
)

// docOfficer sees every case, but not every field: no right over the system.
var docOfficer = app.Actor{ID: "off", Name: "Officer", Roles: []string{"officer"}}

// a case type with a public and a secret question for a file, and one in a table
func docSetup(t *testing.T) (*dashRun, func(name string) map[string]any) {
	r := reportSetup(t)
	file := func(k string) store.DataField {
		return store.DataField{Key: k, Label: strings.ToUpper(k), Type: "file"}
	}
	if err := r.s.S.PutProcess(r.ctx, &store.ProcessDef{Key: "con", Name: "สัญญา"}); err != nil {
		t.Fatal(err)
	}
	if err := r.s.S.PutVersion(r.ctx, &store.Version{ID: "con-1", ProcessKey: "con", No: 1, Status: store.Published, Model: &store.CaseModel{Data: []store.DataField{
		{Key: "agency", Label: "Agency", Type: "org"}, file("contract"), file("salary"), {Key: "lines", Label: "Lines", Type: "list", Columns: []store.DataField{file("bill")}}}}}); err != nil {
		t.Fatal(err)
	}
	up := func(name string) map[string]any {
		f, err := r.s.UploadFile(r.ctx, reportMaker, "", name, []byte("text of "+name))
		if err != nil {
			t.Fatal(err)
		}
		return map[string]any{"id": f.ID, "name": f.Name, "size": float64(f.Size)}
	}
	return r, up
}

func TestDocumentsInFolders(t *testing.T) {
	r, up := docSetup(t)
	c1 := r.add("con", "2026-11-05", "", map[string]any{"agency": "a", "contract": []any{up("a.txt")}, "salary": []any{up("pay.txt")}, "lines": []any{map[string]any{"bill": []any{up("a.txt")}}, map[string]any{}}})
	r.add("con", "2026-08-05", "", map[string]any{"agency": "b", "contract": []any{up("old.txt")}})
	r.add("con", "2026-12-05", "2026-12-06", map[string]any{"agency": "a"})
	if _, err := r.s.SetFieldAccess(r.ctx, exportAdmin, "con-1", map[string]app.FieldAccess{"salary": {HiddenFor: []string{"officer"}}}); err != nil {
		t.Fatal(err)
	}
	q := app.DocQuery{DocView: app.DocView{Types: []string{"con"}, By: []string{"created.fiscalYear", "data.agency"}}}
	l, err := r.s.Documents(r.ctx, docOfficer, q)
	if err != nil || len(l.Folders) != 2 || l.Folders[0].Name != "2570" || l.Folders[0].Files != 2 || l.Folders[1].Name != "2569" || len(l.Files) != 0 || l.Level != "ปีงบประมาณ" {
		t.Fatalf("years %+v %v", l, err)
	}
	q.Path = []string{l.Folders[0].Key}
	if l, err = r.s.Documents(r.ctx, docOfficer, q); err != nil || len(l.Folders) != 1 || l.Folders[0].Name != "กรม เอ" || l.Names[0] != "2570" {
		t.Fatalf("agencies %+v %v", l, err)
	}
	q.Path = append(q.Path, l.Folders[0].Key)
	if l, err = r.s.Documents(r.ctx, docOfficer, q); err != nil || len(l.Files) != 2 || l.Files[0].Number != "Nc4" || strings.Contains(l.Files[0].Name+l.Files[1].Name, "pay") {
		t.Fatalf("files %+v %v", l, err)
	}
	// words search everything under the folder
	if l, err = r.s.Documents(r.ctx, docOfficer, app.DocQuery{DocView: q.DocView, Q: "OLD"}); err != nil || len(l.Files) != 1 || l.Files[0].Name != "old.txt" {
		t.Fatalf("search %+v %v", l, err)
	}
	// together: two files of the same name both arrive, the list says what is there, and each is in the audit of its case
	var b bytes.Buffer
	if err := r.s.DocumentsZip(r.ctx, docOfficer, q, "1.2.3.4", &b); err != nil {
		t.Fatal(err)
	}
	z, err := zip.NewReader(bytes.NewReader(b.Bytes()), int64(b.Len()))
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, f := range z.File {
		names = append(names, f.Name)
	}
	if len(names) != 3 || !strings.Contains(strings.Join(names, "|"), "2570/กรม เอ/Nc4/a (2).txt") {
		t.Fatalf("zip %q", names)
	}
	rc, _ := z.Open("รายการเอกสาร.xlsx")
	x, err := excelize.OpenReader(rc)
	if err != nil {
		t.Fatal(err)
	}
	if rows, _ := x.GetRows(x.GetSheetList()[0]); len(rows) != 3 && len(rows) != 4 {
		t.Fatalf("list %q", rows)
	}
	as, err := r.s.S.ListAudit(r.ctx, c1.ID, 100)
	n := 0
	for _, a := range as {
		if a.Action == "file.download" && a.Actor == "off" {
			n++
		}
	}
	if err != nil || n != 2 {
		t.Fatalf("%d downloads written down, %v", n, err)
	}
}

func TestDocumentsKeepWhatIsConfidential(t *testing.T) {
	r, up := docSetup(t)
	secret, plain := up("secret.txt"), up("../../x.txt")
	r.add("con", "2026-11-05", "", map[string]any{"agency": "a", "contract": []any{secret, plain}})
	q := app.DocQuery{DocView: app.DocView{Types: []string{"con"}}}
	if l, err := r.s.Documents(r.ctx, exportAdmin, q); err != nil || len(l.Files) != 2 {
		t.Fatalf("%+v %v", l, err)
	}
	if err := r.s.SetFileClass(r.ctx, reportMaker, secret["id"].(string), "confidential"); err != nil {
		t.Fatal(err)
	}
	var b bytes.Buffer
	if err := r.s.DocumentsZip(r.ctx, exportAdmin, q, "", &b); err != nil {
		t.Fatal(err)
	}
	z, _ := zip.NewReader(bytes.NewReader(b.Bytes()), int64(b.Len()))
	for _, f := range z.File {
		if strings.Contains(f.Name, "secret") || strings.Contains(f.Name, "..") {
			t.Fatalf("in the download: %q", f.Name)
		}
	}
	if err := r.s.DocumentsZip(r.ctx, exportAdmin, app.DocQuery{DocView: q.DocView, IDs: []string{secret["id"].(string)}}, "", &b); !errors.Is(err, app.ErrInvalid) {
		t.Fatalf("a confidential file alone: %v", err)
	}
	// who may not see the cases finds nothing, nor does another organisation
	if _, err := r.s.SaveAccessPolicy(r.ctx, exportAdmin, &store.AccessPolicy{Role: "reader", Entries: []store.AccessEntry{{Target: "case:con", Level: "none"}}}); err != nil {
		t.Fatal(err)
	}
	reader := app.Actor{ID: "rea", Roles: []string{"reader"}}
	if l, err := r.s.Documents(r.ctx, reader, q); err != nil || l.Total != 0 {
		t.Fatalf("%+v %v", l, err)
	}
	if _, err := r.s.MissingFiles(r.ctx, reader, "con", "contract", false); !errors.Is(err, app.ErrInvalid) {
		t.Fatalf("%v", err)
	}
	if l, err := r.s.Documents(store.WithTenant(r.ctx, "other"), exportAdmin, q); err != nil || l.Total != 0 {
		t.Fatalf("%+v %v", l, err)
	}
	if _, err := r.s.Documents(r.ctx, exportAdmin, app.DocQuery{DocView: app.DocView{By: []string{"a", "b", "c", "d"}}}); !errors.Is(err, app.ErrInvalid) {
		t.Fatalf("%v", err)
	}
}

func TestCasesWithoutADocument(t *testing.T) {
	r, up := docSetup(t)
	r.add("con", "2026-11-05", "", map[string]any{"contract": []any{up("a.txt")}, "lines": []any{map[string]any{"bill": []any{up("b.txt")}}, map[string]any{}}})
	r.add("con", "2026-11-06", "", map[string]any{"contract": []any{}})
	r.add("con", "2026-11-07", "2026-11-08", map[string]any{})
	for _, x := range []struct {
		field     string
		running   bool
		total, of int
	}{{"contract", true, 1, 2}, {"contract", false, 2, 3}, {"lines.bill", false, 1, 3}} {
		m, err := r.s.MissingFiles(r.ctx, docOfficer, "con", x.field, x.running)
		if err != nil || m.Total != x.total || m.Of != x.of || len(m.Rows) != x.total {
			t.Errorf("%+v: %+v %v", x, m, err)
		}
	}
	// a question hidden from a person is not offered, and not answered by a guess
	if _, err := r.s.SetFieldAccess(r.ctx, exportAdmin, "con-1", map[string]app.FieldAccess{"contract": {HiddenFor: []string{"officer"}}}); err != nil {
		t.Fatal(err)
	}
	if _, err := r.s.MissingFiles(r.ctx, docOfficer, "con", "contract", false); !errors.Is(err, app.ErrInvalid) {
		t.Fatalf("%v", err)
	}
	if _, err := r.s.MissingFiles(r.ctx, docOfficer, "con", "agency", false); !errors.Is(err, app.ErrInvalid) {
		t.Fatalf("%v", err)
	}
}

// The files of cases a role may not export stay behind.
func TestDocumentsZipAsksForTheRightToExport(t *testing.T) {
	r, up := docSetup(t)
	r.add("con", "2026-11-05", "", map[string]any{"agency": "a", "contract": []any{up("a.txt")}})
	if _, err := r.s.SaveAccessPolicy(r.ctx, exportAdmin, &store.AccessPolicy{Role: "officer", Entries: []store.AccessEntry{{Target: "case:con", Level: "view", Without: []string{app.RightExport}}}}); err != nil {
		t.Fatal(err)
	}
	q := app.DocQuery{DocView: app.DocView{Types: []string{"con"}}}
	if l, err := r.s.Documents(r.ctx, docOfficer, q); err != nil || len(l.Files) != 1 {
		t.Fatalf("the file can still be seen: %+v %v", l, err)
	}
	var b bytes.Buffer
	if err := r.s.DocumentsZip(r.ctx, docOfficer, q, "", &b); !errors.Is(err, app.ErrForbidden) || b.Len() != 0 {
		t.Fatalf("download without the right: %v, %d bytes", err, b.Len())
	}
	if err := r.s.DocumentsZip(r.ctx, exportAdmin, q, "", &b); err != nil {
		t.Fatal(err)
	}
}
