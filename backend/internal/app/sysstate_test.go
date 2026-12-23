package app_test

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/app"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
)

func TestSystemPage(t *testing.T) {
	s, ctx, now := idSetup(t)
	s.PlatformAdmins = []string{sysAdmin.ID} // a shared test database holds organisations of other tests
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	before, err := s.SystemPage(ctx, sysAdmin)
	must(err)
	f := func(id, scan string, size int64, gone bool) {
		must(s.S.(store.FileStore).PutFile(ctx, &store.FileMeta{ID: id, Name: id, Storage: "db", Size: size, Scan: scan, Deleted: gone, UploadedAt: *now}))
	}
	f("sys-a", "clean", 100, false)
	f("sys-b", "pending", 50, false)
	f("sys-c", "", 900, true)
	must(s.S.PutUser(ctx, &store.UserProfile{ID: "sys-u", Active: true}))
	mail := func(id, kind, status, why string) {
		must(s.S.PutOutbox(ctx, &store.OutboxMsg{ID: id, Kind: kind, To: "x@y.test", Status: status, LastError: why, NextRunAt: *now, CreatedAt: now.Add(-time.Hour)}))
	}
	mail("sys-1", "email", "pending", "")
	mail("sys-2", "email", "failed", "no such box")
	mail("sys-3", "webhook", "failed", "other")
	p, err := s.SystemPage(ctx, sysAdmin)
	must(err)
	if z := p.Files["db"]; z.N != before.Files["db"].N+2 || z.Bytes != before.Files["db"].Bytes+150 || p.ToScan != before.ToScan+1 || p.People != before.People+1 {
		t.Errorf("files and people %+v", p.SystemFacts)
	}
	if p.Waiting != 1 || p.Failed != 1 || p.LastError != "no such box" || p.Oldest == nil || !p.Oldest.Equal(now.Add(-time.Hour)) {
		t.Errorf("mail %+v", p.SystemFacts)
	}
	if p.Whole == nil || p.Whole.Looked || p.Whole.Backup != nil {
		t.Errorf("whole %+v", p.Whole)
	}

	dir := t.TempDir()
	t.Setenv("BACKUP_DIR", dir)
	for _, d := range []string{"20270101T010000Z", "20270102T010000Z", ".20270103T010000Z.part"} {
		must(os.Mkdir(filepath.Join(dir, d), 0o700))
		must(os.WriteFile(filepath.Join(dir, d, "database.dump"), []byte("12345"), 0o600))
	}
	p, err = s.SystemPage(ctx, sysAdmin)
	must(err)
	if b := p.Whole.Backup; b == nil || b.At.Format(time.DateOnly) != "2027-01-02" || b.Bytes != 5 {
		t.Errorf("backup %+v", b)
	}

	// another organisation sees its own numbers and nothing of the whole
	p, err = s.SystemPage(store.WithTenant(ctx, "t2"), sysAdmin)
	must(err)
	if p.Whole != nil || p.Failed != 0 || p.Files["db"].N != 0 {
		t.Errorf("another organisation sees %+v %+v", p.Whole, p.SystemFacts)
	}
	if _, err := s.SystemPage(ctx, app.Actor{ID: "sys-u"}); !errors.Is(err, app.ErrForbidden) {
		t.Errorf("anybody: %v", err)
	}
}

func TestPageUse(t *testing.T) {
	s, ctx, now := idSetup(t)
	n := map[string]int{}
	for _, x := range [][2]string{{"", "/cases/SECRET-123"}, {"", "/cases/456"}, {"", "/cases/new"}, {"grants", "/work/abc"}, {"", "/admin/users"}, {"", "/admin/users/somchai"}, {"", ""}, {"<b>", "/cases"}} {
		s.NotePage(ctx, x[0], x[1])
	}
	if err := s.FlushPages(ctx); err != nil {
		t.Fatal(err)
	}
	*now = now.AddDate(0, 0, 1)
	s.NotePage(ctx, "", "/cases/789")
	if err := s.FlushAllTraffic(ctx); err != nil {
		t.Fatal(err)
	}
	u, err := s.PageUse(ctx, sysAdmin, 7)
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range u.Pages {
		n[p.Key] = p.N
	}
	want := map[string]int{"/cases/*": 3, "/cases/new": 1, "/work/*": 1, "/admin/users": 1, "/admin/users/*": 1, "/home": 1, "/cases": 1}
	for k, c := range want {
		if n[k] != c {
			t.Errorf("%s: %d, want %d", k, n[k], c)
		}
	}
	if len(n) != len(want) || u.Total != 9 || len(u.Days) != 7 || u.Days[6].N != 1 || u.Days[5].N != 8 {
		t.Errorf("%+v", u)
	}
	if u, err := s.PageUse(ctx, sysAdmin, 1); err != nil || u.Total != 1 {
		t.Errorf("today only: %+v %v", u, err)
	}
	if u, err := s.PageUse(store.WithTenant(ctx, "t2"), sysAdmin, 7); err != nil || u.Total != 0 {
		t.Errorf("another organisation: %+v %v", u, err)
	}
	if _, err := s.PageUse(ctx, app.Actor{ID: "p"}, 7); !errors.Is(err, app.ErrForbidden) {
		t.Errorf("anybody: %v", err)
	}
	*now = now.AddDate(0, 0, 500)
	if _, err := s.RunPrivacy(ctx); err != nil {
		t.Fatal(err)
	}
	if l, _ := s.S.ListDocs(ctx, "pageuse", ""); len(l) != 0 {
		t.Errorf("%d days kept too long", len(l))
	}
}

func TestHolidays(t *testing.T) {
	s, ctx, _ := idSetup(t)
	rows, err := s.ReadHolidays(ctx, sysAdmin, [][]string{
		{"ลำดับ", "วันที่", "ชื่อ"},
		{"1", "วันพฤหัสบดีที่ 1 มกราคม พ.ศ. 2569", "วันขึ้นปีใหม่"},
		{"2.", "13 - 15 เมษายน ๒๕๖๙", "วันสงกรานต์"},
		{"", ""},
		{"2026-12-10", "Constitution Day"},
		{"05/12/2569", "วันพ่อแห่งชาติ"},
		{"1/1/2569", "ซ้ำ"},
		{"วันหยุดพิเศษ"},
		{"31 ก.พ. 2569", "ไม่มีวันนี้"},
	})
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	bad := 0
	for _, r := range rows {
		if r.Problem != "" {
			bad++
			continue
		}
		got = append(got, r.Date+" "+r.Name)
	}
	want := []string{"2026-01-01 วันขึ้นปีใหม่", "2026-04-13 วันสงกรานต์", "2026-04-14 วันสงกรานต์", "2026-04-15 วันสงกรานต์", "2026-12-10 Constitution Day", "2026-12-05 วันพ่อแห่งชาติ"}
	if !slices.Equal(got, want) || bad != 2 {
		t.Errorf("%q, %d refused", got, bad)
	}
	c := store.Calendar{Holidays: []string{"2026-12-10", "2026-01-01", "2026-12-10"}, HolidayNames: map[string]string{"2026-01-01": " New year ", "2030-01-01": "x"}}
	x, err := s.SaveSettings(ctx, sysAdmin, app.GeneralSettings{Calendar: &c})
	if err != nil || !slices.Equal(x.Calendar.Holidays, []string{"2026-01-01", "2026-12-10"}) || len(x.Calendar.HolidayNames) != 1 || x.Calendar.HolidayNames["2026-01-01"] != "New year" {
		t.Errorf("%+v %v", x.Calendar, err)
	}
	c.Holidays = []string{"5 May"}
	if _, err := s.SaveSettings(ctx, sysAdmin, app.GeneralSettings{Calendar: &c}); !errors.Is(err, app.ErrInvalid) {
		t.Errorf("a wrong date: %v", err)
	}
	if _, err := s.ReadHolidays(ctx, app.Actor{ID: "p"}, [][]string{{"2026-12-10"}}); !errors.Is(err, app.ErrForbidden) {
		t.Errorf("anybody: %v", err)
	}
}

func TestLockSettingsAndIdleCalls(t *testing.T) {
	s, ctx, now := idSetup(t)
	for _, bad := range []store.Security{{LockAfter: 2}, {LockAfter: 11}, {LockMinutes: 1}, {LockMinutes: 2000}} {
		if _, err := s.SaveSecuritySettings(ctx, sysAdmin, bad); !errors.Is(err, app.ErrInvalid) {
			t.Errorf("%+v: %v", bad, err)
		}
	}
	x, err := s.SaveSecuritySettings(ctx, sysAdmin, store.Security{LockAfter: 3, LockMinutes: 60, IdleMinutes: 10, SessionHours: 1})
	if err != nil || x.LockAfter != 3 {
		t.Fatalf("%+v %v", x, err)
	}
	_ = s.S.PutUser(ctx, &store.UserProfile{ID: "p@x.test", Email: "p@x.test", Active: true})
	if err := s.SetUserPassword(ctx, sysAdmin, "p@x.test", "Good-pass-01", false); err != nil {
		t.Fatal(err)
	}
	in := func(p string) (*app.SignInResult, error) { return s.SignIn(ctx, "p@x.test", p) }
	for range 3 {
		_, _ = in("wrong")
	}
	*now = now.Add(59 * time.Minute)
	if _, err := in("Good-pass-01"); err == nil {
		t.Fatal("not locked after three tries for an hour")
	}
	*now = now.Add(2 * time.Minute)
	r, err := in("Good-pass-01")
	if err != nil {
		t.Fatal(err)
	}

	// what the page asks by itself does not keep the session alive
	idle := app.WithIdle(ctx)
	*now = now.Add(6 * time.Minute)
	if _, _, err := s.VerifySession(idle, r.Token); err != nil {
		t.Fatal(err)
	}
	if l := s.SessionLeft(ctx, r.Token); l == nil || l.Left != 240 || l.Idle != 600 || l.Final {
		t.Fatalf("%+v", l)
	}
	if _, _, err := s.VerifySession(ctx, r.Token); err != nil || s.SessionLeft(ctx, r.Token).Left != 600 {
		t.Fatalf("used again: %v", err)
	}
	for range 6 {
		*now = now.Add(8 * time.Minute)
		if _, _, err := s.VerifySession(ctx, r.Token); err != nil {
			t.Fatal(err)
		}
	}
	if l := s.SessionLeft(ctx, r.Token); l == nil || !l.Final || l.Left != 360 {
		t.Fatalf("the longest time: %+v", l)
	}
	*now = now.Add(5 * time.Minute)
	if _, _, err := s.VerifySession(idle, r.Token); err != nil {
		t.Fatal(err)
	}
	*now = now.Add(6 * time.Minute)
	if _, _, err := s.VerifySession(idle, r.Token); err == nil || s.SessionLeft(ctx, r.Token).Left != 0 {
		t.Fatal("the session does not end")
	}
}
