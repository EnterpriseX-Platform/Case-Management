package app_test

import (
	"errors"
	"testing"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/app"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
)

func TestFormCopiesAndParts(t *testing.T) {
	k := newKit(t, map[string][]string{"ann": {"clerk"}})
	f, err := k.s.UploadFile(k.ctx, designer, "", "guide.txt", []byte("guide"))
	k.ok(err)
	note := map[string]any{"key": "n", "label": "Note", "type": "note", "files": []any{map[string]any{"id": f.ID, "name": f.Name, "size": float64(f.Size)}}}
	src := []any{map[string]any{"key": "h", "label": "Head", "type": "section"}, note}
	_, err = k.s.PutForm(k.ctx, designer, store.Form{Key: "one", Name: "One", Schema: map[string]any{"fields": src}})
	k.ok(err)
	// a copy has its own key and files, and never replaces a form
	c, err := k.s.CopyForm(k.ctx, designer, "one", "two", "Two")
	k.ok(err)
	fileOf := func(fs any, i int) string { return idOf(fs.([]any)[i].(map[string]any)["files"].([]any)[0]) }
	if c.Version != 1 || fileOf(c.Schema["fields"], 1) == f.ID {
		t.Fatal(c)
	}
	if _, err := k.s.CopyForm(k.ctx, designer, "one", "two", "Again"); !errors.Is(err, app.ErrConflict) {
		t.Fatal("a form was replaced by a copy", err)
	}
	if _, err := k.s.CopyForm(k.ctx, annClerk, "one", "three", "Three"); !errors.Is(err, app.ErrForbidden) {
		t.Fatal(err)
	}
	// a section to use again
	one, _ := k.s.S.GetForm(k.ctx, "one")
	if _, err := k.s.SaveFormPart(k.ctx, annClerk, app.FormPart{Key: "p", Name: "P", Fields: one.Schema["fields"].([]any)}); !errors.Is(err, app.ErrForbidden) {
		t.Fatal(err)
	}
	if _, err := k.s.SaveFormPart(k.ctx, designer, app.FormPart{Key: "p", Name: "P", Fields: []any{map[string]any{"key": "x", "type": "nonsense"}}}); !errors.Is(err, app.ErrInvalid) {
		t.Fatal(err)
	}
	p, err := k.s.SaveFormPart(k.ctx, designer, app.FormPart{Key: "p", Name: "P", Fields: one.Schema["fields"].([]any)})
	k.ok(err)
	if fileOf(p.Fields, 1) == f.ID {
		t.Fatal("the section shares the file of the form")
	}
	// put into another form: once more a file of its own
	three, err := k.s.PutForm(k.ctx, designer, store.Form{Key: "three", Name: "Three", Schema: map[string]any{"fields": p.Fields}})
	k.ok(err)
	kept, err := k.s.FormParts(k.ctx, designer)
	k.ok(err)
	if len(kept) != 1 || fileOf(three.Schema["fields"], 1) == fileOf(any(kept[0].Fields), 1) {
		t.Fatal(kept)
	}
	if _, err := k.s.FormParts(k.ctx, annClerk); !errors.Is(err, app.ErrForbidden) {
		t.Fatal(err)
	}
	k.ok(k.s.DeleteFormPart(k.ctx, designer, "p"))
	if err := k.s.DeleteFormPart(k.ctx, designer, "p"); !errors.Is(err, store.ErrNotFound) {
		t.Fatal(err)
	}
	if _, data, err := k.s.OpenFile(k.ctx, annClerk, fileOf(three.Schema["fields"], 1), "", "download", ""); err != nil || string(data) != "guide" {
		t.Fatal(err)
	}
}
