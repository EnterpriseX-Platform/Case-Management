package app_test

import (
	"context"
	"encoding/base64"
	"io"
	"mime"
	"mime/multipart"
	"net/mail"
	"strings"
	"testing"
	"time"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/app"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
)

func TestLookForSomeDays(t *testing.T) {
	ctx := context.Background()
	st := newStore(t)
	s := app.New(st, nil, []byte("x"))
	admin := app.Actor{ID: "adm", Roles: []string{app.RoleAdmin}}
	now := time.Date(2026, 10, 12, 23, 30, 0, 0, time.UTC) // already the 13th in Bangkok
	s.Now = func() time.Time { return now }
	if err := st.UpdateSettings(ctx, func(x *store.Settings) error { x.Calendar.TZ = "Asia/Bangkok"; return nil }); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SaveTheme(ctx, admin, &store.Theme{Accent: "#0f62fe", Font: "Comic Sans"}); err == nil {
		t.Fatal("a font the system does not have was taken")
	}
	if _, err := s.SaveTheme(ctx, admin, &store.Theme{Product: "Budget", Accent: "#0f62fe", Font: "Sarabun"}); err != nil {
		t.Fatal(err)
	}
	day := store.TimedTheme{Name: "Memorial day", From: "2026-10-13", To: "2026-10-13", Grey: true, Theme: store.Theme{Accent: "#393939", Product: "other"}}
	if _, err := s.SaveThemeTimes(ctx, app.Actor{ID: "x"}, []store.TimedTheme{day}); err == nil {
		t.Fatal("anybody changes the look")
	}
	if _, err := s.SaveThemeTimes(ctx, admin, []store.TimedTheme{day, {Name: "Week", From: "2026-10-10", To: "2026-10-13"}}); err == nil {
		t.Fatal("two looks for one day were taken")
	}
	if _, err := s.SaveThemeTimes(ctx, admin, []store.TimedTheme{day}); err != nil {
		t.Fatal(err)
	}
	if x := s.ThemeNow(ctx); x.Now == nil || !x.Now.Grey || x.Accent != "#0f62fe" || x.Now.Theme.Product != "" {
		t.Fatalf("on the day: %+v", x)
	}
	now = now.Add(24 * time.Hour)
	if x := s.ThemeNow(ctx); x.Now != nil {
		t.Fatal("the look stays after its day")
	}
}

func TestMailHasTheLook(t *testing.T) {
	ctx := context.Background()
	st := newStore(t)
	s := app.New(st, nil, []byte("x"))
	logo := base64.StdEncoding.EncodeToString([]byte("png"))
	if _, err := s.SaveTheme(ctx, app.Actor{ID: "adm", Roles: []string{app.RoleAdmin}}, &store.Theme{Product: "งบประมาณ", Header: "#ffd700", Logo: "data:image/png;base64," + logo}); err != nil {
		t.Fatal(err)
	}
	old := app.Mailer
	defer func() { app.Mailer = old }()
	var got app.Mail
	app.Mailer = func(m app.Mail) error { got = m; return nil }
	now := s.Now()
	_ = st.PutOutbox(ctx, &store.OutboxMsg{ID: "m1", Kind: "email", To: "a@example.test", Subject: "งานใหม่ <b>\r\nBcc: spy@example.test", Body: "ดูที่ https://x.example.test/a?b=1&c=2\r\n<script>", Status: "pending", NextRunAt: now, CreatedAt: now})
	if _, err := s.RunOutbox(ctx, 5); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(got.HTML, "<script>") || !strings.Contains(got.HTML, `href="https://x.example.test/a?b=1&amp;c=2"`) || !strings.Contains(got.HTML, "background:#ffd700;color:#000000") || !strings.Contains(got.HTML, "งบประมาณ") {
		t.Fatal(got.HTML)
	}
	raw, err := app.MailBytes(got)
	if err != nil {
		t.Fatal(err)
	}
	m, err := mail.ReadMessage(strings.NewReader(string(raw)))
	if err != nil || m.Header.Get("Bcc") != "" {
		t.Fatalf("a title adds a line to the header: %v %v", err, m.Header)
	}
	if sub, _ := new(mime.WordDecoder).DecodeHeader(m.Header.Get("Subject")); !strings.HasPrefix(sub, "งานใหม่ <b>") {
		t.Fatal(sub)
	}
	types := []string{}
	var walk func(typ string, r io.Reader)
	walk = func(typ string, r io.Reader) {
		kind, p, _ := mime.ParseMediaType(typ)
		types = append(types, kind)
		if strings.HasPrefix(kind, "multipart/") {
			mr := multipart.NewReader(r, p["boundary"])
			for {
				x, err := mr.NextPart()
				if err != nil {
					return
				}
				walk(x.Header.Get("Content-Type"), x)
			}
		}
	}
	walk(m.Header.Get("Content-Type"), m.Body)
	if s := strings.Join(types, " "); s != "multipart/mixed multipart/related multipart/alternative text/plain text/html image/png" {
		t.Fatal(s)
	}
}
