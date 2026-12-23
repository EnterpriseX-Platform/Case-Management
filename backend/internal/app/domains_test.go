package app_test

import (
	"context"
	"errors"
	"net"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/app"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/id"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
)

// A domain leads to a site only while DNS says so, and nobody takes it from
// somebody who can still prove it.
func TestSiteDomains(t *testing.T) {
	t.Setenv("PUBLIC_WEB_URL", "https://case.example.test")
	t.Setenv("PLATFORM_HOSTS", "old.example.test, .inside.example.test")
	home := context.Background()
	st := newStore(t)
	s := app.New(st, nil, []byte("x"))
	now := time.Date(2026, 5, 1, 3, 0, 0, 0, time.UTC)
	s.Now = func() time.Time { return now }
	dns, broken := map[string][]string{}, false
	s.LookupTXT = func(_ context.Context, name string) ([]string, error) {
		if broken {
			return nil, &net.DNSError{Err: "server failure", IsTemporary: true}
		}
		if x := dns[name]; len(x) > 0 {
			return x, nil
		}
		return nil, &net.DNSError{Err: "no such host", IsNotFound: true}
	}
	// the memory store and a shared database both hold the platform's records for every organisation
	host := "fund-" + strings.ToLower(id.New()) + ".example.test"
	other := "org" + strings.ToLower(strings.ReplaceAll(id.New(), "-", ""))[:20]
	must(t, st.(store.Tenants).PutTenantDef(home, &store.TenantDef{Key: other, Name: other, Active: true}))
	octx := store.WithTenant(home, other)
	for _, c := range []context.Context{home, octx} {
		_, err := s.CreateApp(c, sysAdmin, "front", store.Text{Th: "หน้าบ้าน"})
		must(t, err)
		must(t, st.PutUser(c, &store.UserProfile{ID: "adm", Name: "Adm", Roles: []string{app.RoleAdmin}, Active: true}))
	}
	for _, bad := range []string{"", "localhost", "a.localhost", "fund", "10.0.0.1", "10.0.0.1:80", "::1", "case.example.test", "https://case.example.test/", "old.example.test", "x.inside.example.test", "a b.go.th", "-a.go.th", "a..th", "fund.example.test/x", "x_y.go.th", "fund.go.123"} {
		if _, err := s.AddSiteDomain(home, sysAdmin, "front", bad); err == nil {
			t.Fatal("taken:", bad)
		}
	}
	if _, err := s.AddSiteDomain(home, designer, "front", host); !errors.Is(err, app.ErrForbidden) {
		t.Fatal(err)
	}
	if d, err := s.AddSiteDomain(home, sysAdmin, "front", "https://ตัวอย่าง.ไทย/"); err != nil || d.Host != "xn--72c1a1bt4awk9o.xn--o3cw4h" {
		t.Fatal(d, err)
	}
	d, err := s.AddSiteDomain(home, sysAdmin, "front", " "+host+". ")
	must(t, err)
	at := func(want string) {
		t.Helper()
		x, err := s.SiteAt(home, host+":443")
		if want == "" && !errors.Is(err, store.ErrNotFound) || want != "" && (err != nil || x.Tenant != want || x.App != "front" || x.Main != "https://case.example.test") {
			t.Fatal(x, err, "want", want)
		}
	}
	d, err = s.CheckSiteDomain(home, sysAdmin, "front", host)
	if err != nil || d.State != "waiting" || d.Checked == nil {
		t.Fatal(d, err)
	}
	at("")
	dns[d.Name] = []string{"v=spf1", d.Value}
	if d, err = s.CheckSiteDomain(home, sysAdmin, "front", host); err != nil || d.State != "proven" {
		t.Fatal(d, err)
	}
	at(s.HomeTenant())
	// somebody else writes it down: nothing changes, also not with a record beside the first
	o, err := s.AddSiteDomain(octx, sysAdmin, "front", host)
	must(t, err)
	if o.Value == d.Value {
		t.Fatal("two claims share a token")
	}
	o, err = s.CheckSiteDomain(octx, sysAdmin, "front", host)
	if err != nil || o.State != "waiting" {
		t.Fatal(o, err)
	}
	dns[d.Name] = []string{d.Value, o.Value}
	if _, err := s.CheckSiteDomain(octx, sysAdmin, "front", host); !errors.Is(err, app.ErrConflict) {
		t.Fatal(err)
	}
	at(s.HomeTenant())
	// the domain changed hands
	dns[d.Name] = []string{o.Value}
	if o, err = s.CheckSiteDomain(octx, sysAdmin, "front", host); err != nil || o.State != "proven" {
		t.Fatal(o, err)
	}
	at(other)
	all, err := s.SiteDomains(home, sysAdmin, "front")
	must(t, err)
	if i := slices.IndexFunc(all, func(x app.SiteDomain) bool { return x.Host == host }); all[i].State != "lost" || all[i].Off == nil {
		t.Fatalf("%+v", all)
	}
	// name servers that fail change nothing; a record that is gone counts, and after a week it is over
	broken, now = true, now.Add(25*time.Hour)
	_, err = s.RunSites(octx)
	must(t, err)
	all, _ = s.SiteDomains(octx, sysAdmin, "front")
	if all[0].State != "proven" {
		t.Fatal(all)
	}
	broken = false
	delete(dns, d.Name)
	_, err = s.RunSites(octx)
	must(t, err)
	at(other)
	if all, _ = s.SiteDomains(octx, sysAdmin, "front"); all[0].State != "lost" {
		t.Fatal(all)
	}
	if ns, _ := st.ListNotifications(octx, "adm", 10); len(ns) != 1 {
		t.Fatal("the administrators were not told", ns)
	}
	now = now.Add(7 * 24 * time.Hour)
	_, err = s.RunSites(octx)
	must(t, err)
	at("")
	// it comes back when the record does, and goes with the app
	dns[d.Name] = []string{o.Value}
	_, err = s.CheckSiteDomain(octx, sysAdmin, "front", host)
	must(t, err)
	at(other)
	must(t, s.DeleteApp(octx, sysAdmin, "front"))
	at("")
}
