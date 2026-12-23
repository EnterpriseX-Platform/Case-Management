package app_test

import (
	"context"
	"strings"
	"testing"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/app"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/id"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
)

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

// An administrator types the name of a secret: whatever they type, it is
// one of their own organisation.
func TestSecretsBelongToAnOrganisation(t *testing.T) {
	st := newStore(t)
	s := app.New(st, nil, []byte("x"))
	home := context.Background()
	acme := "acme" + strings.ToLower(strings.ReplaceAll(id.New(), "-", ""))[:12]
	must(t, st.(store.Tenants).PutTenantDef(home, &store.TenantDef{Key: acme, Name: "Acme", Active: true}))
	actx := store.WithTenant(home, acme)
	own := "CM_SECRET_" + strings.ToUpper(acme) + "__ERP_HOOK"
	t.Setenv("CM_SECRET_ERP_HOOK", "of home")
	t.Setenv(own, "of acme")
	for _, c := range []struct {
		ctx        context.Context
		name, want string
	}{
		{home, "erp_hook", "of home"}, {home, "erp-hook", "of home"}, {actx, "ERP.hook", "of acme"},
		{home, acme + "__erp_hook", ""}, {home, acme + "--erp_hook", ""}, {home, acme + "_.erp_hook", ""},
		{actx, "x__erp_hook", ""}, {actx, "_erp_hook", ""}, {actx, "other", ""}, {home, "", ""}, {actx, "", ""},
	} {
		if got := s.SecretValue(c.ctx, c.name); got != c.want {
			t.Errorf("%s gives %q", c.name, got)
		}
	}
	// the call of a connector carries the secret of its own organisation
	con := &store.Connector{Key: "k", Name: "K", Method: "GET", URL: "http://127.0.0.1:1/${secret:erp_hook}"}
	if r, _ := s.CallConnector(actx, con, nil, ""); r == nil || r.Request["url"] != "http://127.0.0.1:1/of acme" && r.Request["url"] != "http://127.0.0.1:1/of%20acme" {
		t.Fatalf("%+v", r)
	}
	// what is named and not set is told at the start
	adm := app.Actor{ID: "adm", Roles: []string{app.RoleAdmin}}
	_, err := s.SaveWebhook(actx, adm, &store.Webhook{Name: "Stock", URL: "https://stock.example.test", Events: []string{"*"}, Secret: "stock", Active: true})
	must(t, err)
	told := strings.Join(s.SecretProblems(home), "\n")
	if !strings.Contains(told, "CM_SECRET_"+strings.ToUpper(acme)+"__STOCK of webhook Stock") || strings.Contains(told, "ERP_HOOK") {
		t.Fatal(told)
	}
}
