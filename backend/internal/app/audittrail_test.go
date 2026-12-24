package app_test

import (
	"context"
	"encoding/json"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/app"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
)

// personalCase publishes a case type with a personal field and starts a case.
func personalCase(t *testing.T, s *app.Service, ctx context.Context) *store.Case {
	t.Helper()
	if _, err := s.CreateProcess(ctx, designer, store.ProcessDef{Key: "help", Name: "Help"}); err != nil {
		t.Fatal(err)
	}
	v, _, err := s.CreateDraft(ctx, designer, "help", secretFlow, "", 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.PutModel(ctx, designer, v.ID, &app.CaseModel{Data: []store.DataField{
		{Key: "idcard", Label: "ID card", Type: "text", Personal: "personal"}, {Key: "topic", Label: "Topic", Type: "text"},
		{Key: "secret", Label: "Secret", Type: "text", HiddenFor: []string{"viewer"}}}}); err != nil {
		t.Fatal(err)
	}
	if err := s.PutBindings(ctx, designer, v.ID, []store.Binding{{NodeID: "t", Role: "clerk"}}); err != nil {
		t.Fatal(err)
	}
	publish(t, s, ctx, v.ID)
	c, err := s.StartCase(ctx, clerk, app.StartInput{ProcessKey: "help", Vars: map[string]any{"idcard": "1111111111111", "topic": "road", "secret": "s3"}})
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestPersonalValuesAreClosedInTheTrail(t *testing.T) {
	ctx := context.Background()
	s := app.New(newStore(t), nil, []byte("x"))
	c := personalCase(t, s, ctx)
	w := inbox(t, s, ctx, clerk, c.ID)[0]
	if _, err := s.Claim(ctx, clerk, w.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Complete(ctx, clerk, w.ID, map[string]any{"idcard": "2222222222222", "topic": "bridge"}); err != nil {
		t.Fatal(err)
	}
	raw, _ := s.S.ListAudit(ctx, c.ID, 0)
	b, _ := json.Marshal(raw)
	if x := string(b); strings.Contains(x, "1111111111111") || strings.Contains(x, "2222222222222") || !strings.Contains(x, "bridge") {
		t.Fatal("personal values stand open in the trail: ", x)
	}
	find := func(as []*store.Audit, action string) map[string]any {
		for _, a := range as {
			if a.Action == action {
				return a.Data
			}
		}
		t.Fatal("no entry ", action)
		return nil
	}
	// the case shows them, with what stood there before
	d := find(s.CaseAudit(ctx, app.Actor{ID: "x"}, c, app.FieldView{}, 0), "work.complete")
	if d["before"].(map[string]any)["idcard"] != "1111111111111" || d["data"].(map[string]any)["idcard"] != "2222222222222" || d["before"].(map[string]any)["topic"] != "road" {
		t.Fatal(d)
	}
	d = find(s.CaseAudit(ctx, app.Actor{ID: "x"}, c, app.FieldView{Hidden: map[string]bool{"idcard": true}}, 0), "work.complete")
	if x, _ := json.Marshal(d); strings.Contains(string(x), "2222222222222") {
		t.Fatal("a hidden field shows in the trail of the case")
	}
	// the search over the whole trail keeps them closed
	p, err := s.SearchAudit(ctx, app.Actor{ID: "aud", Roles: []string{app.RoleAuditor, "viewer"}}, store.AuditQuery{Ref: c.ID})
	if err != nil {
		t.Fatal(err)
	}
	x, _ := json.Marshal(p)
	if strings.Contains(string(x), "2222222222222") || strings.Contains(string(x), `"s3"`) || p.Cases[c.ID] != c.Number {
		t.Fatal(string(x))
	}
	// throwing the key away erases them, and only them
	if err := s.S.DeleteDoc(ctx, "casekey", c.ID); err != nil {
		t.Fatal(err)
	}
	d = find(s.CaseAudit(ctx, app.Actor{ID: "x"}, c, app.FieldView{}, 0), "work.complete")
	if d["erased"] != true || d["data"].(map[string]any)["topic"] != "bridge" {
		t.Fatal(d)
	}
}

func TestSearchingTheTrail(t *testing.T) {
	ctx := app.WithOrigin(context.Background(), "10.0.0.7")
	s := app.New(newStore(t), nil, []byte("x"))
	now := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
	s.Now = func() time.Time { return now }
	c := personalCase(t, s, ctx)
	day2 := now.Add(24 * time.Hour)
	now = day2
	for range 3 { // one visit
		if err := s.Viewed(ctx, clerk, c); err != nil {
			t.Fatal(err)
		}
	}
	s.Refused(ctx, clerk, "PUT /api/theme", "/api/theme")
	auditor := app.Actor{ID: "aud", Roles: []string{app.RoleAuditor}}
	find := func(q store.AuditQuery) []*store.Audit {
		t.Helper()
		p, err := s.SearchAudit(ctx, auditor, q)
		if err != nil {
			t.Fatal(err)
		}
		return p.Items
	}
	if as := find(store.AuditQuery{Action: "case.view"}); len(as) != 1 || as[0].IP != "10.0.0.7" || as[0].Actor != clerk.ID {
		t.Fatal(as)
	}
	if as := find(store.AuditQuery{Denied: true}); len(as) != 1 || as[0].Ref != "/api/theme" {
		t.Fatal(as)
	}
	if as := find(store.AuditQuery{Action: "case.", To: day2}); len(as) != 1 || as[0].Action != "case.start" {
		t.Fatal(as)
	}
	if as := find(store.AuditQuery{From: day2, Actor: clerk.ID}); len(as) != 2 {
		t.Fatal(as)
	}
	// pages follow each other without a gap or a double
	seen, q := map[int64]bool{}, store.AuditQuery{Limit: 2}
	for {
		p, err := s.SearchAudit(ctx, auditor, q)
		if err != nil {
			t.Fatal(err)
		}
		for _, a := range p.Items {
			if seen[a.Seq] {
				t.Fatal("twice: ", a.Seq)
			}
			seen[a.Seq] = true
		}
		if q.Before = p.Before; q.Before == 0 {
			break
		}
	}
	if all := mustAudit(t, s.S, ctx); len(all) != len(seen) {
		t.Fatalf("%d of %d entries", len(seen), len(all))
	}
	if _, err := s.SearchAudit(ctx, clerk, store.AuditQuery{}); err == nil {
		t.Fatal("anybody may read the trail")
	}
	f, err := s.ExportAudit(ctx, auditor, store.AuditQuery{})
	if err != nil || len(f.Data) == 0 {
		t.Fatal(err)
	}
	if as := find(store.AuditQuery{Action: "export.audit"}); len(as) != 1 {
		t.Fatal("the export is not in the trail")
	}
}

func TestTheChainShowsEveryChange(t *testing.T) {
	ctx := context.Background()
	st := newStore(t)
	s := app.New(st, nil, []byte("x"))
	personalCase(t, s, ctx)
	r, err := s.CheckAudit(ctx, sysAdmin)
	if err != nil || len(r.Problems) != 0 || r.Sealed < 5 || r.Head == "" {
		t.Fatal(r, err)
	}
	personalCase2 := func() { // more entries after the first check
		if _, err := s.SaveTheme(ctx, sysAdmin, &store.Theme{Product: "A"}); err != nil {
			t.Fatal(err)
		}
	}
	personalCase2()
	if r, err = s.CheckAudit(ctx, sysAdmin); err != nil || len(r.Problems) != 0 || r.Waiting != 0 {
		t.Fatal(r, err)
	}
	// a second key takes over; what the first sealed still checks
	t.Setenv("CM_DATA_KEY", "another key")
	personalCase2()
	if r, err = s.CheckAudit(ctx, sysAdmin); err != nil || len(r.Problems) != 0 {
		t.Fatal(r, err)
	}

	url := os.Getenv("CM_TEST_DATABASE_URL")
	if url == "" {
		t.Skip("changing rows behind the server's back needs Postgres")
	}
	db, err := pgx.Connect(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close(ctx)
	tenant := st.(interface{ DefaultTenant() string }).DefaultTenant()
	hack := func(kind, sql string) {
		t.Helper()
		tx, err := db.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := tx.Exec(ctx, `SELECT set_config('cm.tenant','*',true)`); err != nil {
			t.Fatal(err)
		}
		tag, err := tx.Exec(ctx, sql, tenant)
		if err != nil || tag.RowsAffected() == 0 {
			t.Fatal(kind, tag, err)
		}
		if err := tx.Commit(ctx); err != nil {
			t.Fatal(err)
		}
		if _, err := s.SealAudit(ctx); err != nil {
			t.Fatal(err)
		}
		r, err := s.VerifyAudit(ctx)
		if err != nil {
			t.Fatal(err)
		}
		for _, p := range r.Problems {
			if p.Kind == kind {
				return
			}
		}
		t.Fatalf("%s was not noticed: %+v", kind, r.Problems)
	}
	hack("changed", `UPDATE cm_audit SET data=jsonb_set(data,'{actor}','"somebody"') WHERE tenant_id=$1 AND seq=(SELECT seq FROM cm_audit WHERE tenant_id=$1 ORDER BY seq OFFSET 2 LIMIT 1)`)
	hack("missing", `DELETE FROM cm_audit WHERE tenant_id=$1 AND seq=(SELECT seq FROM cm_audit WHERE tenant_id=$1 ORDER BY seq OFFSET 1 LIMIT 1)`)
	hack("backdated", `INSERT INTO cm_audit(tenant_id,at,ref,data) SELECT tenant_id, at - interval '3 days', ref, data FROM cm_audit WHERE tenant_id=$1 ORDER BY seq LIMIT 1`)
	// the end cut off, entries and links together
	hack("link", `WITH cut AS (DELETE FROM cm_audit_seal WHERE tenant_id=$1 AND no >= (SELECT max(no)-3 FROM cm_audit_seal WHERE tenant_id=$1) RETURNING seq)
		DELETE FROM cm_audit WHERE tenant_id=$1 AND seq IN (SELECT seq FROM cut)`)
}

func TestTheServerItselfCannotChangeTheTrail(t *testing.T) {
	url := os.Getenv("CM_TEST_DATABASE_URL")
	if url == "" {
		t.Skip("needs Postgres")
	}
	ctx := context.Background()
	newStore(t)
	db, err := pgx.Connect(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close(ctx)
	if _, err := db.Exec(ctx, `SET ROLE cm_app`); err != nil {
		t.Skip("no role cm_app here: ", err)
	}
	for _, sql := range []string{`UPDATE cm_audit SET ref='x'`, `DELETE FROM cm_audit`, `UPDATE cm_audit_seal SET hash='x'`, `DELETE FROM cm_audit_seal`, `UPDATE cm_traffic SET data=''`, `DELETE FROM cm_traffic`} {
		if _, err := db.Exec(ctx, sql); err == nil || !strings.Contains(err.Error(), "permission denied") {
			t.Error(sql, err)
		}
	}
}
