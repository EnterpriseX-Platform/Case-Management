package app_test

import (
	"archive/zip"
	"bytes"
	"errors"
	"strings"
	"testing"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/app"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
)

// filesSetup: one case opened by the clerk; the case type is restricted
// so a role without a policy cannot see it.
func filesSetup(t *testing.T) (*wm, *store.Case) {
	t.Helper()
	w := wmSetup(t, store.Binding{Role: "clerk"})
	adm := app.Actor{ID: "adm", Roles: []string{app.RoleAdmin}}
	if _, err := w.s.SaveAccessPolicy(w.ctx, adm, &store.AccessPolicy{Role: "clerk", Entries: []store.AccessEntry{
		{Target: "case:intake", Level: "work", Scope: []store.ViewRule{{Field: "createdBy", Op: "eq", Value: "$me"}}, Actions: []string{"create"}}}}); err != nil {
		t.Fatal(err)
	}
	c, err := w.s.StartCase(w.ctx, clerk, app.StartInput{ProcessKey: "intake", FiscalYear: 2027, Title: "Roof repair request",
		Vars: map[string]any{"note": "leaking roof in the north wing"}})
	if err != nil {
		t.Fatal(err)
	}
	return w, c
}

var outsider = app.Actor{ID: "eve", Roles: []string{"auditor"}}

func TestFileUploadDownloadAccessAudit(t *testing.T) {
	w, c := filesSetup(t)
	ctx, s := w.ctx, w.s
	if _, err := s.UploadFile(ctx, clerk, c.ID, "empty.txt", nil); !errors.Is(err, app.ErrInvalid) {
		t.Fatalf("empty file accepted: %v", err)
	}
	if _, err := s.UploadFile(ctx, clerk, c.ID, "run.exe", []byte("MZ")); !errors.Is(err, app.ErrInvalid) {
		t.Fatalf("disallowed type accepted: %v", err)
	}
	if _, err := s.UploadFile(ctx, outsider, c.ID, "a.txt", []byte("x")); !errors.Is(err, app.ErrForbidden) {
		t.Fatalf("outsider uploaded: %v", err)
	}
	f, err := s.UploadFile(ctx, clerk, c.ID, "quote.txt", []byte("supplier quote 4,200"))
	if err != nil {
		t.Fatal(err)
	}
	if len(f.SHA256) != 64 || f.Size != 20 {
		t.Fatalf("meta %+v", f)
	}
	meta, data, err := s.OpenFile(ctx, clerk, f.ID, "", "preview", "10.0.0.7")
	if err != nil || string(data) != "supplier quote 4,200" || meta.Name != "quote.txt" {
		t.Fatalf("open: %v %q", err, data)
	}
	if _, _, err := s.OpenFile(ctx, outsider, f.ID, "", "download", "10.0.0.8"); !errors.Is(err, app.ErrForbidden) {
		t.Fatalf("outsider opened file: %v", err)
	}
	audit, _ := s.S.ListAudit(ctx, c.ID, 50)
	found := false
	for _, a := range audit {
		// a text file is never shown inline, so a preview is logged as a download
		if a.Action == "file.download" && a.Actor == clerk.ID && a.Data["ip"] == "10.0.0.7" && a.Data["file"] == f.ID {
			found = true
		}
	}
	if !found {
		t.Fatalf("no file-open audit entry: %+v", audit)
	}
	list, err := s.CaseFiles(ctx, clerk, c.ID, false)
	if err != nil || len(list) != 1 {
		t.Fatalf("list %v %d", err, len(list))
	}
	if _, err := s.CaseFiles(ctx, outsider, c.ID, false); !errors.Is(err, app.ErrForbidden) {
		t.Fatal("outsider listed files")
	}
	if err := s.DeleteFile(ctx, clerk, f.ID, ""); !errors.Is(err, app.ErrInvalid) {
		t.Fatal("deleted without a reason")
	}
	if err := s.DeleteFile(ctx, clerk, f.ID, "wrong file"); err != nil {
		t.Fatal(err)
	}
	if list, _ := s.CaseFiles(ctx, clerk, c.ID, false); len(list) != 0 {
		t.Fatal("deleted file still listed")
	}
	if _, _, err := s.OpenFile(ctx, clerk, f.ID, "", "download", ""); !errors.Is(err, store.ErrNotFound) {
		t.Fatal("deleted file opened")
	}
}

// A file uploaded from a form before it is tied to a case is private to the
// uploader; once case data references it, case viewers can open it.
func TestFileAttachedThroughCaseData(t *testing.T) {
	w, c := filesSetup(t)
	ctx, s := w.ctx, w.s
	f, err := s.UploadFile(ctx, clerk, "", "photo.png", pngBytes())
	if err != nil {
		t.Fatal(err)
	}
	if f.ContentType != "image/png" || !app.Inline(f) {
		t.Fatalf("type %s", f.ContentType)
	}
	boss := app.Actor{ID: "boss", Roles: []string{app.RoleSupervisor}}
	if _, _, err := s.OpenFile(ctx, boss, f.ID, "", "preview", ""); !errors.Is(err, app.ErrForbidden) {
		t.Fatal("unattached file opened by someone else")
	}
	cur, _ := s.S.GetCase(ctx, c.ID)
	cur.Instance.Vars["photo"] = []any{map[string]any{"id": f.ID, "name": f.Name, "size": float64(f.Size)}}
	if err := s.S.PutCase(ctx, cur); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.OpenFile(ctx, boss, f.ID, c.ID, "preview", ""); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.S.(store.FileStore).GetFile(ctx, f.ID); got.CaseID != c.ID {
		t.Fatal("file not attached")
	}
}

func pngBytes() []byte {
	return append([]byte("\x89PNG\r\n\x1a\n"), make([]byte, 32)...)
}

func TestExtractText(t *testing.T) {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	fw, _ := zw.Create("word/document.xml")
	fw.Write([]byte(`<w:document xmlns:w="x"><w:body><w:p><w:r><w:t>Contract</w:t></w:r><w:r><w:t> renewal</w:t></w:r></w:p><w:p><w:r><w:t>Second</w:t></w:r></w:p></w:body></w:document>`))
	zw.Close()
	if got := app.ExtractText("a.docx", buf.Bytes()); !strings.Contains(got, "Contract renewal\nSecond") {
		t.Fatalf("docx %q", got)
	}
	pdf := "%PDF-1.4\n1 0 obj\n<< /Length 44 >>\nstream\nBT /F1 12 Tf (Invoice \\(final\\)) Tj [(Tot) -20 (al)] TJ ET\nendstream\nendobj\n"
	if got := app.ExtractText("a.pdf", []byte(pdf)); !strings.Contains(got, "Invoice (final)") || !strings.Contains(got, "Total") {
		t.Fatalf("pdf %q", got)
	}
	if got := app.ExtractText("a.csv", []byte("a,b\n1,2")); got != "a,b\n1,2" {
		t.Fatalf("csv %q", got)
	}
}

// Who may not see a field sees neither a new version of its file nor the one
// that stood there before.
func TestHiddenFilesStayHiddenWhenReplaced(t *testing.T) {
	k := newKit(t, map[string][]string{"fin": {"finance"}, "cl": {"clerk"}})
	fin, cl := app.Actor{ID: "fin", Roles: []string{"finance"}}, app.Actor{ID: "cl", Roles: []string{"clerk"}}
	k.publish("med", flow(`<userTask id="a" name="A" cm:role="finance"/>`, `<userTask id="b" name="B" cm:role="finance"/>`), &store.CaseModel{Data: []store.DataField{
		{Key: "slip", Label: "Slip", Type: "list", HiddenFor: []string{"clerk"}}, {Key: "plan", Label: "Plan", Type: "list"}}})
	c := k.start(fin, "med", nil)
	up := func(name string) (string, []any) { // as a form does: on the case at once
		f, err := k.s.UploadFile(k.ctx, fin, c.ID, name, []byte("words"+strings.TrimSuffix(name, ".txt")))
		k.ok(err)
		return f.ID, []any{map[string]any{"id": f.ID, "name": f.Name, "size": float64(f.Size)}}
	}
	one, slip := up("one.txt")
	plan, open := up("plan.txt")
	k.ok(k.do(fin, c.ID, "a", map[string]any{"slip": slip, "plan": open}))
	v2, err := k.s.UploadVersion(k.ctx, fin, one, "two.txt", []byte("wordstwo"))
	k.ok(err)
	p2, err := k.s.UploadVersion(k.ctx, fin, plan, "plan2.txt", []byte("wordsplan"))
	k.ok(err)
	check := func(when string, ids ...string) {
		t.Helper()
		for _, id := range ids {
			if _, _, err := k.s.OpenFile(k.ctx, cl, id, c.ID, "download", ""); !errors.Is(err, app.ErrForbidden) {
				t.Errorf("%s: opened: %v", when, err)
			}
		}
		if _, _, err := k.s.OpenFile(k.ctx, cl, p2.ID, "", "download", ""); err != nil {
			t.Errorf("%s: a file of a field that can be seen: %v", when, err)
		}
		if fs, err := k.s.CaseFiles(k.ctx, cl, c.ID, false); err != nil || len(fs) != 2 {
			t.Errorf("%s: listed %+v %v", when, fs, err)
		}
		if l, err := k.s.Documents(k.ctx, cl, app.DocQuery{DocView: app.DocView{Types: []string{"med"}}}); err != nil || len(l.Files) != 1 || l.Files[0].ID != p2.ID {
			t.Errorf("%s: documents %+v %v", when, l, err)
		}
		if r, err := k.s.Search(k.ctx, cl, app.SearchInput{Q: "wordstwo"}); err != nil || len(r) != 0 {
			t.Errorf("%s: found by its text: %+v %v", when, r, err)
		}
	}
	check("a new version", one, v2.ID)
	three, other := up("three.txt")
	k.ok(k.do(fin, c.ID, "b", map[string]any{"slip": other}))
	check("another file", one, v2.ID, three)
	if fs, _ := k.s.CaseFiles(k.ctx, fin, c.ID, false); len(fs) != 5 {
		t.Fatalf("who sees the field: %+v", fs)
	}
}

// Naming the file of an announcement in an answer does not make it a file of
// the case.
func TestAnswersCannotTakeAFileOfThePage(t *testing.T) {
	k := newKit(t, map[string][]string{"cl": {"clerk"}, "bob": {"driver"}})
	cl, bob := app.Actor{ID: "cl", Roles: []string{"clerk"}}, app.Actor{ID: "bob", Roles: []string{"driver"}}
	k.publish("ask", flow(`<userTask id="a" name="A" cm:role="clerk"/>`), nil)
	for role, level := range map[string]string{"driver": "none", "clerk": "work"} {
		_, err := k.s.SaveAccessPolicy(k.ctx, exportAdmin, &store.AccessPolicy{Role: role, Entries: []store.AccessEntry{{Target: "case:ask", Level: level, AllActions: true}}})
		k.ok(err)
	}
	fs := k.s.S.(store.FileStore)
	pic, err := k.s.UploadFile(k.ctx, designer, "", "a.png", pngBytes())
	k.ok(err)
	f, err := fs.GetFile(k.ctx, pic.ID)
	k.ok(err)
	f.Owner = "page:home"
	k.ok(fs.PutFile(k.ctx, f))
	named := map[string]any{"photo": map[string]any{"id": f.ID, "name": "a.png", "size": 1.0}}
	if _, err := k.s.StartCase(k.ctx, cl, app.StartInput{ProcessKey: "ask", Title: "T", Vars: named}); err == nil {
		t.Fatal("a case was opened with a file of the page")
	}
	c := k.start(cl, "ask", nil)
	c, err = k.s.S.GetCase(k.ctx, c.ID)
	k.ok(err)
	c.Instance.Vars["photo"] = named["photo"] // answered before that was refused
	k.ok(k.s.S.PutCase(k.ctx, c))
	if l, err := k.s.CaseFiles(k.ctx, cl, c.ID, false); err != nil || len(l) != 0 {
		t.Fatalf("the case took it: %+v %v", l, err)
	}
	if _, _, err := k.s.OpenFile(k.ctx, bob, f.ID, "", "preview", ""); err != nil {
		t.Fatalf("the picture of the page is gone for others: %v", err)
	}
	f.CaseID = c.ID // taken before this was refused
	k.ok(fs.PutFile(k.ctx, f))
	if _, _, err := k.s.OpenFile(k.ctx, bob, f.ID, "", "preview", ""); err != nil {
		t.Fatalf("one that was taken: %v", err)
	}
	if err := k.s.DeleteFile(k.ctx, exportAdmin, f.ID, "x"); err == nil {
		t.Fatal("deleted from the case")
	}
}

// A file that is put into the case before the form is sent says which field
// it is for, and a file taken out of a field by hand stays as hidden as it was.
func TestFilesNameTheirField(t *testing.T) {
	k := newKit(t, map[string][]string{"fin": {"finance"}, "cl": {"clerk"}})
	fin, cl, boss := app.Actor{ID: "fin", Roles: []string{"finance"}}, app.Actor{ID: "cl", Roles: []string{"clerk"}}, app.Actor{ID: "boss", Roles: []string{app.RoleAdmin}}
	k.publish("med", flow(`<userTask id="a" name="A" cm:role="finance"/>`, `<userTask id="b" name="B" cm:role="finance"/>`), &store.CaseModel{Data: []store.DataField{
		{Key: "slip", Label: "Slip", Type: "list", HiddenFor: []string{"clerk"}}, {Key: "plan", Label: "Plan", Type: "list"}}})
	c := k.start(fin, "med", nil)
	sees := func(id string) bool {
		_, _, err := k.s.OpenFile(k.ctx, cl, id, c.ID, "download", "")
		return err == nil
	}
	hid, err := k.s.UploadFor(k.ctx, fin, c.ID, "slip", "one.txt", []byte("one"))
	k.ok(err)
	open, err := k.s.UploadFor(k.ctx, fin, c.ID, "plan", "two.txt", []byte("two"))
	k.ok(err)
	if sees(hid.ID) || !sees(open.ID) {
		t.Fatal("before the form is sent", sees(hid.ID), sees(open.ID))
	}
	k.ok(k.do(fin, c.ID, "a", map[string]any{"slip": []any{map[string]any{"id": hid.ID, "name": hid.Name, "size": 3.0}}}))
	if _, err := k.s.SetVars(k.ctx, boss, c.ID, map[string]any{"slip": nil}, "wrong paper"); err != nil {
		t.Fatal(err)
	}
	if sees(hid.ID) {
		t.Fatal("taken out by hand, it is open")
	}
}
