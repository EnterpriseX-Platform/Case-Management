package app_test

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/app"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/importer"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
)

var annClerk = app.Actor{ID: "ann", Roles: []string{"clerk"}}

func noteOf(f *store.Form) map[string]any {
	return f.Schema["fields"].([]any)[0].(map[string]any)
}
func idOf(m any) string { x, _ := m.(map[string]any)["id"].(string); return x }

// The picture and the files of a text belong to its form: everyone who fills
// it in may open them, each copy of the form has its own, and they travel in a pack.
func TestTextsInForms(t *testing.T) {
	k := newKit(t, map[string][]string{"ann": {"clerk"}})
	up := func(by app.Actor, name string, b []byte) map[string]any {
		f, err := k.s.UploadFile(k.ctx, by, "", name, b)
		k.ok(err)
		return map[string]any{"id": f.ID, "name": f.Name, "size": float64(f.Size)}
	}
	pic, doc := up(designer, "how.png", pngBytes()), up(designer, "guide.txt", []byte("guide"))
	put := func(key string, note map[string]any) (*store.Form, error) {
		return k.s.PutForm(k.ctx, designer, store.Form{Key: key, Name: key, Schema: map[string]any{"fields": []any{note, map[string]any{"key": "a", "label": "A", "type": "text"}}}})
	}
	note := func() map[string]any {
		return map[string]any{"key": "n", "label": "Note", "type": "note", "text": "**Read** this", "image": pic, "files": []any{doc}}
	}
	if _, err := put("ask", note()); err != nil {
		t.Fatal(err)
	}
	if _, data, err := k.s.OpenFile(k.ctx, annClerk, idOf(pic), "", "preview", ""); err != nil || !bytes.Equal(data, pngBytes()) {
		t.Fatal(err)
	}
	// a file somebody else keeps cannot be shown to everyone this way
	private := up(annClerk, "mine.txt", []byte("mine"))
	if _, err := put("ask", map[string]any{"key": "n", "label": "Note", "type": "note", "files": []any{private}}); !errors.Is(err, app.ErrInvalid) {
		t.Fatal("somebody else's file was taken into a form", err)
	}
	// the same text in another form: files of its own
	other, err := put("other", note())
	k.ok(err)
	if id := idOf(noteOf(other)["image"]); id == "" || id == idOf(pic) {
		t.Fatal("a copied form shares the files of the first", id)
	}
	// it asks nothing: what is sent for it is not kept
	k.publish("ask", flow(`<userTask id="t" cm:assignee="${initiator}" cm:form="ask"/>`), nil)
	c := k.start(annClerk, "ask", nil)
	k.ok(k.do(annClerk, c.ID, "t", map[string]any{"a": "x", "n": "sent anyway"}))
	if v := k.vars(c.ID); v["a"] != "x" || v["n"] != nil {
		t.Fatal(v)
	}
	// and in a pack to another organisation's system
	v, err := k.s.ResolveVersion(k.ctx, "ask", 0)
	k.ok(err)
	pack, name, err := k.s.ExportApp(k.ctx, "ask", v.ID)
	k.ok(err)
	b, err := importer.Parse(name, pack, importer.Options{})
	k.ok(err)
	s2 := app.New(newStore(t), nil, []byte("x"))
	if _, err := importer.Commit(k.ctx, s2, designer, b, name); err != nil {
		t.Fatal(err)
	}
	f2, err := s2.S.GetForm(k.ctx, "ask")
	k.ok(err)
	n := noteOf(f2)
	if n["data"] != nil || idOf(n["image"]) == idOf(pic) {
		t.Fatal(n)
	}
	if _, data, err := s2.OpenFile(k.ctx, annClerk, idOf(n["files"].([]any)[0]), "", "download", ""); err != nil || string(data) != "guide" {
		t.Fatal(string(data), err)
	}
	if f, _ := k.s.S.GetForm(k.ctx, "ask"); idOf(noteOf(f)["image"]) != idOf(pic) {
		t.Fatal("packing changed the form itself")
	}
	if _, err := put("ask", map[string]any{"key": "n", "label": "Note", "type": "note", "text": strings.Repeat("x", 20_001)}); err == nil {
		t.Fatal("a text without end was taken")
	}
}

func TestPublicFormFiles(t *testing.T) {
	ctx := context.Background()
	s := app.New(newStore(t), nil, []byte("x"))
	up := func() map[string]any {
		f, err := s.UploadFile(ctx, designer, "", "guide.txt", []byte("guide"))
		if err != nil {
			t.Fatal(err)
		}
		return map[string]any{"id": f.ID, "name": f.Name, "size": float64(f.Size)}
	}
	open, inner := up(), up()
	publicApp(t, s, ctx, map[string]any{"key": "n", "label": "Note", "type": "note", "files": []any{open}})
	if _, err := s.PutForm(ctx, designer, store.Form{Key: "inner", Name: "Inner", Schema: map[string]any{"fields": []any{map[string]any{"key": "n", "label": "Note", "type": "note", "files": []any{inner}}}}}); err != nil {
		t.Fatal(err)
	}
	if _, data, err := s.PublicFile(ctx, idOf(open)); err != nil || string(data) != "guide" {
		t.Fatal(err)
	}
	if _, _, err := s.PublicFile(ctx, idOf(inner)); !errors.Is(err, store.ErrNotFound) {
		t.Fatal("a file of an inner form is open to everyone", err)
	}
}

// The end of a project worked out from its start, and its length.
func TestDatesInForms(t *testing.T) {
	k := newKit(t, map[string][]string{"ann": {"clerk"}})
	k.form("plan", `[{"key":"start","label":"Start","type":"date"},{"key":"days","label":"Days","type":"number"},{"key":"end","label":"End","type":"date","calc":"addDays(start, days)"},
		{"key":"length","label":"Months","type":"number","calc":"monthsBetween(start, addDays(end, 1))"}]`)
	k.publish("plan", flow(`<userTask id="t" cm:assignee="${initiator}" cm:form="plan"/>`), nil)
	c := k.start(annClerk, "plan", nil)
	k.ok(k.do(annClerk, c.ID, "t", map[string]any{"start": "2026-10-01", "days": 364.0, "end": "2030-01-01", "length": 99.0}))
	if v := k.vars(c.ID); v["end"] != "2027-09-30" || v["length"] != 12.0 {
		t.Fatal(v)
	}
}

// Kinds, size and number of files are checked on the files themselves.
func TestFileQuestions(t *testing.T) {
	k := newKit(t, map[string][]string{"ann": {"clerk"}})
	up := func(name string, b []byte) map[string]any {
		f, err := k.s.UploadFile(k.ctx, annClerk, "", name, b)
		k.ok(err)
		return map[string]any{"id": f.ID, "name": f.Name, "size": float64(f.Size)}
	}
	k.form("up", `[{"key":"pics","label":"Pictures","type":"file","accept":["image"],"max":2,"maxMB":0.001},
		{"key":"rows","label":"Rows","type":"table","columns":[{"key":"doc","label":"Paper","type":"file","accept":["text","pdf"],"max":1}]}]`)
	k.publish("up", flow(`<userTask id="t" cm:assignee="${initiator}" cm:form="up"/>`, `<userTask id="u" cm:assignee="${initiator}" cm:form="up"/>`), nil)
	c := k.start(annClerk, "up", nil)
	pic, txt := up("a.png", pngBytes()), up("a.txt", []byte("a"))
	big := up("b.png", append(pngBytes(), make([]byte, 2000)...))
	lie := map[string]any{"id": txt["id"], "name": "a.png", "size": 1.0}
	small := map[string]any{"id": big["id"], "name": "b.png", "size": 1.0}
	type m = map[string]any
	for name, data := range map[string]m{"kind": {"pics": []any{txt}}, "a made-up name": {"pics": []any{lie}}, "size": {"pics": []any{small}}, "number": {"pics": []any{pic, pic, pic}},
		"not there": {"pics": []any{m{"id": "x", "name": "x.png", "size": 1.0}}}, "in a row": {"rows": []any{m{"doc": []any{txt}}, m{"doc": []any{pic}}}}, "number in a row": {"rows": []any{m{"doc": []any{txt, txt}}}}} {
		if err := k.do(annClerk, c.ID, "t", data); !errors.Is(err, app.ErrInvalid) {
			t.Fatal(name, err)
		}
	}
	k.ok(k.do(annClerk, c.ID, "t", m{"pics": []any{pic}, "rows": []any{m{"doc": []any{txt}}}}))
	k.ok(k.do(annClerk, c.ID, "u", m{"pics": []any{pic}, "rows": []any{m{"doc": []any{txt}}}}))
	if fs, err := k.s.CaseFiles(k.ctx, annClerk, c.ID, false); err != nil || len(fs) != 2 {
		t.Fatal("the file of a row is no file of the case", fs, err)
	}
	for _, bad := range []string{`"accept":["exe"]`, `"maxMB":0`, `"max":0`, `"max":1.5`} {
		if _, err := k.s.PutForm(k.ctx, designer, formOf(t, "bad", `[{"key":"f","label":"F","type":"file",`+bad+`}]`)); !errors.Is(err, app.ErrInvalid) {
			t.Fatal(bad, err)
		}
	}
}
