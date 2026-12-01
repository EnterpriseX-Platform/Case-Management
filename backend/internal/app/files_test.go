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
