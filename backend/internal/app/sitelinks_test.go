package app_test

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/png"
	"strings"
	"testing"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/app"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/id"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
	"golang.org/x/crypto/bcrypt"
)

// Letters lead where the person can go on: to the domain of the site once it
// is proven, and to the request itself for somebody with an account.
func TestLettersLeadToTheSite(t *testing.T) {
	app.PasswordCost = bcrypt.MinCost
	t.Setenv("PUBLIC_WEB_URL", "https://case.example.test")
	ready := app.MailReady
	app.MailReady = func() bool { return true }
	defer func() { app.MailReady = ready }()
	ctx := app.WithLang(context.Background(), "en")
	s := app.New(newStore(t), nil, []byte("x"))
	s.BuiltIn = true
	siteApp(t, s, ctx, "offered", nil)
	host := "fund-" + strings.ToLower(id.New()) + ".example.test"
	d, err := s.AddSiteDomain(ctx, sysAdmin, "front", host)
	must(t, err)
	if x, _ := s.SiteAddress(ctx, "front"); strings.Contains(x, host) {
		t.Fatal("led to a domain nobody proved", x)
	}
	s.LookupTXT = func(context.Context, string) ([]string, error) { return []string{d.Value}, nil }
	if d, err = s.CheckSiteDomain(ctx, sysAdmin, "front", host); err != nil || d.State != "proven" {
		t.Fatal(d, err)
	}
	send := func(ctx context.Context) *app.Receipt {
		f, err := s.PublicForm(ctx, "front", "ask")
		must(t, err)
		r, err := s.PublicSend(ctx, "front", "ask", f.Ticket, f.Notice.Sum, map[string]any{"name": "Ann", "mail": "ann@example.test", "agree": true})
		must(t, err)
		return r
	}
	send(ctx)
	tokenIn(t, s, ctx, "https://"+host+"/track")
	ann := visitorAccount(t, s, ctx, "Ann")
	tokenIn(t, s, ctx, "https://"+host+"/signup/verify#")
	r := send(app.WithOutsider(ctx, ann))
	tokenIn(t, s, ctx, "https://"+host+"/me/"+r.ID)
}

// A picture is for everybody only while a page of a site shows it.
func TestPicturesOfASite(t *testing.T) {
	ctx := context.Background()
	s := app.New(newStore(t), nil, []byte("x"))
	siteApp(t, s, ctx, "none", nil)
	var b bytes.Buffer
	must(t, png.Encode(&b, image.NewRGBA(image.Rect(0, 0, 2, 2))))
	put := func(key string) string {
		f, err := s.UploadFile(ctx, designer, "", key+".png", b.Bytes())
		must(t, err)
		sc, err := s.S.GetScreen(ctx, key)
		must(t, err)
		rows := []any{map[string]any{"cols": []any{map[string]any{"widget": "image", "alt": "x", "image": map[string]any{"id": f.ID, "name": f.Name, "size": float64(f.Size)}}}}}
		_, err = s.PutScreen(ctx, designer, store.Screen{Key: key, Name: sc.Name, Kind: sc.Kind, Rev: sc.Rev, Layout: map[string]any{"rows": rows}})
		must(t, err)
		return f.ID
	}
	open := func(id string) bool {
		_, _, err := s.PublicFile(ctx, id)
		if err != nil && !errors.Is(err, store.ErrNotFound) {
			t.Fatal(err)
		}
		return err == nil
	}
	shown, inner := put("start"), put("inner")
	if open(shown) {
		t.Fatal("open before the release")
	}
	x, err := s.RequestRelease(ctx, designer, "front", "")
	must(t, err)
	_, err = s.DecideRelease(ctx, approver, "front", x.No, true, "")
	must(t, err)
	if !open(shown) || open(inner) {
		t.Fatal("shown", open(shown), "inner", open(inner))
	}
}
