package app_test

import (
	"context"
	"errors"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/app"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
)

func TestTrafficData(t *testing.T) {
	ctx := context.Background()
	s := app.New(newStore(t), nil, []byte("x"))
	now := time.Now()
	s.Now = func() time.Time { return now }
	auditor := app.Actor{ID: "au", Roles: []string{app.RoleAuditor}}
	use := func(ctx context.Context, user, ip, path string, at time.Time) {
		s.NoteTraffic(ctx, store.TrafficUse{At: at, User: user, IP: ip, Method: "GET", Path: path, Status: 200})
	}
	flush := func(ctx context.Context) {
		t.Helper()
		if _, err := s.FlushTraffic(ctx); err != nil {
			t.Fatal(err)
		}
	}
	other := store.WithTenant(ctx, "other-"+now.Format("150405.000000"))
	old := now.AddDate(0, 0, -120)
	use(ctx, "ann", "10.0.0.1", "/api/work", old)
	flush(ctx)
	for i := range 5 {
		use(ctx, "ann", "10.0.0.1", "/api/work", now.Add(time.Duration(i-10)*time.Second))
	}
	use(ctx, "", "10.0.0.9", "/api/auth/login", now.Add(-time.Second))
	use(other, "zoe", "10.9.9.9", "/api/work", now.Add(-time.Second))
	flush(ctx)
	flush(ctx) // nothing new: no empty link
	flush(other)
	use(ctx, "bob", "10.0.0.2", "/api/cases", now.Add(-time.Second))

	find := func(q store.TrafficQuery) *app.TrafficPage {
		t.Helper()
		q.From, q.To = now.AddDate(0, 0, -1), now
		p, err := s.SearchTraffic(ctx, auditor, q)
		if err != nil {
			t.Fatal(err)
		}
		return p
	}
	if p := find(store.TrafficQuery{}); len(p.Items) != 2 || p.Days != 90 || p.Since == nil || p.Since.After(old.Add(time.Second)) {
		t.Fatalf("%+v", p)
	}
	if p := find(store.TrafficQuery{User: "ann"}); len(p.Items) != 1 || p.Items[0].Count != 5 || p.Items[0].Last.Sub(p.Items[0].At) < 3*time.Second {
		t.Fatalf("%+v", p.Items)
	}
	if p := find(store.TrafficQuery{IP: "10.0.0.9"}); len(p.Items) != 1 || p.Items[0].User != "" {
		t.Fatalf("%+v", p.Items)
	}
	if _, err := s.SearchTraffic(ctx, app.Actor{ID: "ann", Roles: []string{app.RoleSupervisor}}, store.TrafficQuery{From: old, To: now}); !errors.Is(err, app.ErrForbidden) {
		t.Fatalf("open to anybody: %v", err)
	}
	if _, err := s.SearchTraffic(ctx, auditor, store.TrafficQuery{From: old, To: now}); !errors.Is(err, app.ErrInvalid) {
		t.Fatalf("four months at once: %v", err)
	}
	if f, err := s.ExportTraffic(ctx, auditor, store.TrafficQuery{From: now.AddDate(0, 0, -1), To: now}); err != nil || len(f.Data) == 0 {
		t.Fatal(err)
	}
	as, err := s.SearchAudit(ctx, auditor, store.AuditQuery{Action: "export.traffic"})
	if err != nil || len(as.Items) != 1 {
		t.Fatalf("looking at it is not in the trail: %v %v", as, err)
	}

	// whole, also after what is too old was removed
	check := func(batches int64, problems int) *app.TrafficCheck {
		t.Helper()
		r, err := s.CheckTraffic(ctx, auditor)
		if err != nil || r.Batches != batches || len(r.Problems) != problems {
			t.Fatalf("%+v %v", r, err)
		}
		return r
	}
	check(3, 0)
	if _, err := s.SaveSecuritySettings(ctx, sysAdmin, store.Security{TrafficDays: 30}); !errors.Is(err, app.ErrInvalid) {
		t.Fatalf("kept for less than the law asks: %v", err)
	}
	if _, err := s.SaveSecuritySettings(ctx, sysAdmin, store.Security{TrafficDays: 180}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.RunTrafficRetention(ctx); err != nil {
		t.Fatal(err)
	}
	check(3, 0) // an officer asked to keep it longer
	if n, err := s.S.DropTraffic(ctx, now); err != nil || n != 1 {
		t.Fatalf("removed %d: %v", n, err) // only the one older than 90 days, whatever was asked
	}
	check(2, 0)

	url := os.Getenv("CM_TEST_DATABASE_URL")
	if url == "" {
		return
	}
	db, err := pgx.Connect(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close(ctx)
	if _, err := db.Exec(ctx, `SELECT set_config('cm.tenant','*',false)`); err != nil {
		t.Fatal(err)
	}
	tenant := s.S.(interface{ DefaultTenant() string }).DefaultTenant()
	for sql, kind := range map[string]string{
		`UPDATE cm_traffic SET data=replace(data,'10.0.0.2','10.0.0.3') WHERE tenant_id=$1 AND data LIKE '%10.0.0.2%'`: "changed",
	} {
		if _, err := db.Exec(ctx, sql, tenant); err != nil {
			t.Fatal(err)
		}
		if r := check(2, 1); r.Problems[0].Kind != kind {
			t.Fatalf("%+v", r.Problems)
		}
	}
	if _, err := db.Exec(ctx, `DELETE FROM cm_traffic WHERE tenant_id=$1 AND no=(SELECT max(no) FROM cm_traffic WHERE tenant_id=$1)`, tenant); err != nil {
		t.Fatal(err)
	}
	if r := check(1, 1); r.Problems[0].Kind != "link" {
		t.Fatalf("the end was cut off: %+v", r.Problems)
	}
}

// What callers send must neither fill the memory nor make the log unreadable,
// and a cut end is seen also after the log grew again.
func TestTrafficAgainstCallers(t *testing.T) {
	ctx := context.Background()
	s := app.New(newStore(t), nil, []byte("x"))
	now := time.Now()
	s.Now = func() time.Time { return now }
	auditor := app.Actor{ID: "au", Roles: []string{app.RoleAuditor}}
	note := func(u store.TrafficUse) {
		u.At = now.Add(-time.Second)
		s.NoteTraffic(ctx, u)
	}
	big := strings.Repeat("x", 100_000)
	note(store.TrafficUse{IP: "10.0.0.1", Method: "GET", Path: "/api/x\x00\xff", App: big, Agent: "a\x00b"})
	for i := range 45_000 {
		note(store.TrafficUse{IP: "2001:db8::" + strconv.Itoa(i), Method: "M" + strconv.Itoa(i), Path: "/api/" + strconv.Itoa(i), App: strconv.Itoa(i)})
	}
	if err := s.FlushAllTraffic(ctx); err != nil {
		t.Fatal(err)
	}
	bs, err := s.S.WalkTraffic(ctx, 0, 100)
	if err != nil || len(bs) != 9 { // 40,001 different ones, 5,000 in a link
		t.Fatalf("%d links: %v", len(bs), err)
	}
	p, err := s.SearchTraffic(ctx, auditor, store.TrafficQuery{From: now.Add(-time.Hour), To: now, IP: "10.0.0.1"})
	if err != nil || len(p.Items) != 1 || p.Items[0].Path != "/api/x??" || len(p.Items[0].App) > 100 {
		t.Fatalf("%+v %v", p, err)
	}
	if r, err := s.CheckTraffic(ctx, auditor); err != nil || len(r.Problems) != 0 {
		t.Fatalf("%+v %v", r, err)
	}

	url := os.Getenv("CM_TEST_DATABASE_URL")
	if url == "" {
		return
	}
	db, err := pgx.Connect(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close(ctx)
	if _, err := db.Exec(ctx, `SELECT set_config('cm.tenant','*',false)`); err != nil {
		t.Fatal(err)
	}
	tenant := s.S.(interface{ DefaultTenant() string }).DefaultTenant()
	if _, err := db.Exec(ctx, `DELETE FROM cm_traffic WHERE tenant_id=$1 AND no>7`, tenant); err != nil {
		t.Fatal(err)
	}
	for i := range 4 {
		note(store.TrafficUse{IP: "10.0.0.2", Method: "GET", Path: "/api/" + strconv.Itoa(i)})
		if err := s.FlushAllTraffic(ctx); err != nil {
			t.Fatal(err)
		}
	}
	for range 2 { // and it stays seen
		if r, err := s.CheckTraffic(ctx, auditor); err != nil || r.HeadNo < 9 || len(r.Problems) != 1 || r.Problems[0].Kind != "link" {
			t.Fatalf("%+v %v", r, err)
		}
	}
	// a young link before an old one: nothing in the middle is removed
	if _, err := db.Exec(ctx, `UPDATE cm_traffic SET to_at = now() - interval '200 days' WHERE tenant_id=$1 AND no IN (1,2,4)`, tenant); err != nil {
		t.Fatal(err)
	}
	if n, err := s.S.DropTraffic(ctx, now); err != nil || n != 2 {
		t.Fatalf("removed %d: %v", n, err)
	}
}
