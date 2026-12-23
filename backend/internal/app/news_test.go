package app_test

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/app"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/engine"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
)

func TestNewsFromDraftToArchive(t *testing.T) {
	ctx := context.Background()
	st := newStore(t)
	s := app.New(st, nil, []byte("x"))
	now := time.Date(2026, 3, 1, 9, 0, 0, 0, time.UTC)
	s.Now = func() time.Time { return now }
	for _, u := range []store.UserProfile{{ID: "ann", Name: "Ann", Active: true, Roles: []string{"clerk"}, Organization: "north"}, {ID: "bob", Active: true, Roles: []string{"driver"}, Organization: "south"}} {
		if err := st.PutUser(ctx, &u); err != nil {
			t.Fatal(err)
		}
	}
	writer := app.Actor{ID: "wri", Roles: []string{app.RoleDesigner, app.RoleApprover}}
	boss := app.Actor{ID: "bos", Roles: []string{app.RoleApprover}}
	ann, bob := app.Actor{ID: "ann", Roles: []string{"clerk"}}, app.Actor{ID: "bob", Roles: []string{"driver"}}
	from, to := now.Add(time.Hour), now.Add(48*time.Hour)
	c := store.NewsContent{Title: store.Text{Th: "ปิดระบบ"}, Body: store.Text{Th: "คืนนี้"}, MustRead: true, Roles: []string{"clerk"}, From: &from, To: &to}
	if _, err := s.SaveNews(ctx, ann, "", 0, c); !errors.Is(err, app.ErrForbidden) {
		t.Fatalf("anybody writes news: %v", err)
	}
	pic, err := s.UploadFile(ctx, writer, "", "a.png", []byte("\x89PNG\r\n\x1a\n0000"))
	if err != nil {
		t.Fatal(err)
	}
	theirs, _ := s.UploadFile(ctx, bob, "", "secret.txt", []byte("private"))
	c.Files = []store.FileRef{{ID: theirs.ID, Name: "secret.txt"}}
	if _, err := s.SaveNews(ctx, writer, "", 0, c); err == nil {
		t.Fatal("a file of somebody else was put into an announcement")
	}
	c.Files, c.Image = nil, &store.FileRef{ID: pic.ID, Name: "a.png"}
	n, err := s.SaveNews(ctx, writer, "", 0, c)
	if err != nil {
		t.Fatal(err)
	}
	step := func(by app.Actor, what, why string) error {
		_, err := s.NewsStep(ctx, by, n.ID, what, why)
		return err
	}
	if err := step(writer, "submit", ""); err != nil {
		t.Fatal(err)
	}
	if err := step(writer, "approve", ""); !errors.Is(err, app.ErrForbidden) {
		t.Fatalf("the writer approves their own text: %v", err)
	}
	if err := step(boss, "return", ""); err == nil {
		t.Fatal("returned without a reason")
	}
	if err := step(boss, "approve", ""); err != nil {
		t.Fatal(err)
	}
	sees := func(by app.Actor) int {
		l, err := s.News(ctx, by)
		if err != nil {
			t.Fatal(err)
		}
		return len(l.Items)
	}
	if sees(ann) != 0 {
		t.Fatal("shown before its time")
	}
	if _, _, err := s.OpenFile(ctx, ann, pic.ID, "", "preview", ""); err == nil {
		t.Fatal("its picture is open before its time")
	}
	now = now.Add(2 * time.Hour)
	if sees(ann) != 1 || sees(bob) != 0 {
		t.Fatalf("clerk %d driver %d", sees(ann), sees(bob))
	}
	if _, err := s.OpenNews(ctx, bob, n.ID, false); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("a driver reads it: %v", err)
	}
	if _, _, err := s.OpenFile(ctx, ann, pic.ID, "", "preview", ""); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.OpenFile(ctx, bob, pic.ID, "", "preview", ""); err == nil {
		t.Fatal("a driver opens its picture")
	}
	if x, err := s.OpenNews(ctx, ann, n.ID, true); err != nil || x.Acked == nil || x.Body.Th != "คืนนี้" {
		t.Fatalf("%+v %v", x, err)
	}
	r, err := s.NewsReport(ctx, writer, n.ID)
	if err != nil || len(r.People) != 1 || r.Acked != 1 {
		t.Fatalf("%+v %v", r, err)
	}
	// a change is not seen until it is approved, and asks again only when told to
	d, _ := s.NewsDraft(ctx, writer, n.ID)
	c.Body.Th, c.AskAgain = "คืนพรุ่งนี้", true
	if _, err := s.SaveNews(ctx, writer, n.ID, d.Rev-1, c); !errors.Is(err, app.ErrConflict) {
		t.Fatalf("an old copy overwrites: %v", err)
	}
	if _, err := s.SaveNews(ctx, writer, n.ID, d.Rev, c); err != nil {
		t.Fatal(err)
	}
	if x, _ := s.OpenNews(ctx, ann, n.ID, false); x.Body.Th != "คืนนี้" {
		t.Fatal("a draft is shown")
	}
	if err := errors.Join(step(writer, "submit", ""), step(boss, "approve", "")); err != nil {
		t.Fatal(err)
	}
	if x, _ := s.OpenNews(ctx, ann, n.ID, false); x.Body.Th != "คืนพรุ่งนี้" || x.Acked != nil {
		t.Fatalf("%+v", x)
	}
	now = now.Add(72 * time.Hour)
	if l, _ := s.News(ctx, ann); len(l.Items) != 1 || !l.Items[0].Older {
		t.Fatalf("%+v", l)
	}
	if err := step(writer, "delete", ""); err == nil {
		t.Fatal("news people have seen was deleted")
	}
	if err := step(writer, "withdraw", ""); err != nil || sees(ann) != 0 {
		t.Fatal(err)
	}
}

// News of an app is for the people of the app, for its roles, and written by
// those who look after it.
func TestNewsOfAnApp(t *testing.T) {
	r := twoApps(t)
	in := engine.WithApp(r.ctx, "alpha")
	n, err := r.s.SaveNews(in, admin, "", 0, store.NewsContent{Title: store.Text{Th: "a"}, Body: store.Text{Th: "b"}})
	if err != nil || n.App != "alpha" {
		t.Fatal(n, err)
	}
	if _, err := r.s.SaveNews(in, app.Actor{ID: "x", Roles: []string{app.RoleDesigner}}, "", 0, n.Draft); !errors.Is(err, app.ErrForbidden) {
		t.Fatalf("a designer of other apps writes news here: %v", err)
	}
	if _, err := r.s.NewsStep(in, admin, n.ID, "submit", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := r.s.NewsStep(in, app.Actor{ID: "adm2", Roles: []string{app.RoleAdmin}}, n.ID, "approve", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := r.s.OpenNews(r.ctx, app.Actor{ID: "stranger"}, n.ID, false); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("a stranger reads news of the app: %v", err)
	}
	if l, err := r.s.News(engine.WithApp(r.ctx, "beta"), admin); err != nil || len(l.Items) != 0 {
		t.Fatalf("news of alpha in beta: %+v %v", l, err)
	}
	if l, err := r.s.News(in, admin); err != nil || len(l.Items) != 1 {
		t.Fatalf("%+v %v", l, err)
	}
}

// A page takes its pictures along in a pack.
func TestPackCarriesPictures(t *testing.T) {
	r := twoApps(t)
	pic, err := r.s.UploadFile(r.ctx, admin, "", "a.png", []byte("\x89PNG\r\n\x1a\n0000"))
	if err != nil {
		t.Fatal(err)
	}
	page := store.Screen{Key: "about", Name: "About", Kind: "portal", Layout: map[string]any{"rows": []any{map[string]any{"cols": []any{
		map[string]any{"widget": "image", "width": 12.0, "image": map[string]any{"id": pic.ID, "name": "a.png", "size": 12.0}}}}}}}
	if _, err := r.s.PutScreen(r.ctx, admin, page); err != nil {
		t.Fatal(err)
	}
	a, _ := r.s.S.GetApp(r.ctx, "alpha")
	c := a.Draft
	c.Menu = append(c.Menu, store.AppMenu{Key: "about", Label: store.Text{Th: "about"}, Kind: "page", Ref: "about"})
	if _, err := r.s.SaveApp(r.ctx, admin, "alpha", app.AppEdit{Rev: a.Rev, Draft: &c}); err != nil {
		t.Fatal(err)
	}
	pack, _, err := r.s.ExportWholeApp(r.ctx, admin, "alpha")
	if err != nil {
		t.Fatal(err)
	}
	z, err := zip.NewReader(bytes.NewReader(pack), int64(len(pack)))
	if err != nil {
		t.Fatal(err)
	}
	f, err := z.Open("screens/about.json")
	if err != nil {
		t.Fatal(err)
	}
	var got store.Screen
	if err := json.NewDecoder(f).Decode(&got); err != nil {
		t.Fatal(err)
	}
	other := app.New(newStore(t), nil, []byte("x"))
	if _, err := other.PutScreen(context.Background(), admin, got); err != nil {
		t.Fatal(err)
	}
	sc, _ := other.S.GetScreen(context.Background(), "about")
	b, _ := json.Marshal(sc.Layout)
	if bytes.Contains(b, []byte(`"data"`)) || !bytes.Contains(b, []byte(`"id"`)) {
		t.Fatalf("%s", b)
	}
	if sc, _ := r.s.S.GetScreen(r.ctx, "about"); sc.Layout["rows"].([]any)[0].(map[string]any)["cols"].([]any)[0].(map[string]any)["image"].(map[string]any)["id"] != pic.ID {
		t.Fatal("exporting changed the page")
	}
}
