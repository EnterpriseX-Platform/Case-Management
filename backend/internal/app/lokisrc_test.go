package app_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/app"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
)

// An external Loki source is queried through its HTTP API with the
// configured tenant and secret, and answers in the event-log shape.
func TestExternalLoki(t *testing.T) {
	s, ctx, _ := opsSetup(t, &flaky{})
	admin := app.Actor{ID: "adm", Roles: []string{app.RoleAdmin}}
	t.Setenv("CM_SECRET_LOKI_TOKEN", "tok")
	var gotAuth, gotTenant, gotQuery string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth, gotTenant = r.Header.Get("Authorization"), r.Header.Get("X-Scope-OrgID")
		switch {
		case strings.HasSuffix(r.URL.Path, "/labels"):
			w.Write([]byte(`{"status":"success","data":["app","level"]}`))
		case strings.Contains(r.URL.Path, "/label/"):
			w.Write([]byte(`{"status":"success","data":["a","b"]}`))
		default:
			gotQuery = r.URL.Query().Get("query")
			if strings.HasPrefix(gotQuery, "{") {
				w.Write([]byte(`{"status":"success","data":{"resultType":"streams","result":[{"stream":{"app":"a","level":"error"},"values":[["1764500000000000000","boom"],["1764500001000000000","bang"]]}]}}`))
			} else {
				w.Write([]byte(`{"status":"success","data":{"resultType":"matrix","result":[{"metric":{"app":"a"},"values":[[1764500000,"3"],[1764500060,"5"]]}]}}`))
			}
		}
	}))
	defer srv.Close()
	if _, err := s.SaveSources(ctx, admin, []store.LogSource{{Name: "Bad", URL: "ftp://x"}}); err == nil {
		t.Fatal("bad URL accepted")
	}
	ss, err := s.SaveSources(ctx, admin, []store.LogSource{{Name: "Ops Loki", URL: srv.URL, Tenant: "t1", Secret: "loki_token"}})
	if err != nil {
		t.Fatal(err)
	}
	sid := ss[0].ID
	r, err := s.QueryLogs(ctx, admin, app.LogRequest{Source: sid, Query: `{app="a"}`, From: time.Unix(1764499000, 0), To: time.Unix(1764501000, 0)})
	if err != nil || r.Kind != "logs" || len(r.Rows) != 2 || r.Rows[0].Line != "bang" {
		t.Fatalf("streams: %+v %v", r, err)
	}
	if gotAuth != "Bearer tok" || gotTenant != "t1" {
		t.Fatalf("auth %q tenant %q", gotAuth, gotTenant)
	}
	m, err := s.QueryLogs(ctx, admin, app.LogRequest{Source: sid, Query: `sum(rate({app="a"}[$__auto]))`, From: time.Unix(1764499000, 0), To: time.Unix(1764501000, 0)})
	if err != nil || m.Kind != "matrix" || len(m.Series[0].Points) != 2 || strings.Contains(gotQuery, "$__auto") {
		t.Fatalf("matrix: %+v %v (query %s)", m, err, gotQuery)
	}
	ls, err := s.LabelsFor(ctx, admin, sid, time.Time{}, time.Time{}, "")
	if err != nil || len(ls) != 2 || len(ls[0].Values) != 2 {
		t.Fatalf("labels: %+v %v", ls, err)
	}
	clerkView := app.Actor{ID: "x", Roles: []string{"clerk"}}
	if _, err := s.QueryLogs(ctx, clerkView, app.LogRequest{Source: sid, Query: `{app="a"}`}); err == nil {
		t.Fatal("role not listed on the source queried it")
	}
}
