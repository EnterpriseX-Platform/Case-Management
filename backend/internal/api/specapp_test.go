package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/app"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
)

const specFlow = `<definitions xmlns="http://www.omg.org/spec/BPMN/20100524/MODEL" xmlns:cm="http://enterprisex.io/schema/cm/1.0"><process id="p" isExecutable="true">
<startEvent id="s"/><sequenceFlow id="f1" sourceRef="s" targetRef="give"/><userTask id="give" name="Hand in" cm:role="clerk" cm:form="hand-in"/><sequenceFlow id="f2" sourceRef="give" targetRef="e"/><endEvent id="e"/></process></definitions>`

// A system that knows nothing but the document it reads: the calls of the
// document are the calls of the server, and what the document forbids the
// server refuses.
func TestSystemWorksFromTheDescription(t *testing.T) {
	st := store.NewMemory()
	svc := app.New(st, nil, []byte("secret"))
	ctx := t.Context()
	admin := app.SystemActor("seed", app.RoleAdmin, app.RoleDesigner)
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	_, err := svc.PutForm(ctx, admin, store.Form{Key: "hand-in", Name: "Hand in", Schema: map[string]any{"fields": []any{
		map[string]any{"key": "subject", "label": "Subject", "type": "text", "required": true, "minLen": 5.0},
		map[string]any{"key": "amount", "label": "Amount", "type": "number", "required": true, "max": 100.0}}}})
	must(err)
	_, err = svc.CreateProcess(ctx, admin, store.ProcessDef{Key: "letter", Name: "Letter"})
	must(err)
	v, _, err := svc.CreateDraft(ctx, admin, "letter", specFlow, "", 0)
	must(err)
	for i, step := range []string{"submit", "approve", "publish"} {
		_, err := svc.Transition(ctx, app.SystemActor(fmt.Sprint("p", i), app.RoleAdmin), v.ID, step)
		must(err)
	}
	for _, key := range []string{"alpha", "beta"} {
		c := store.AppContent{Name: store.Text{Th: key}, Roles: []store.AppRole{{Key: "clerk", Name: store.Text{Th: "clerk"}}},
			Parts: []store.AppPart{{Process: "letter", VersionID: v.ID, Rules: []store.AppPartRule{{Role: "clerk", Create: true, See: "all"}}}}}
		must(svc.S.PutApp(ctx, &store.App{Key: key, Status: "live", Live: 1, Last: 1, Draft: c}))
		must(svc.S.PutAppRelease(ctx, &store.AppRelease{App: key, No: 1, Status: "live", Content: c}))
	}
	svc = app.New(st, nil, []byte("secret")) // reads the apps that were just stored
	h := (&Server{S: svc}).Handler()
	account := func(key string) string {
		sa, err := svc.AddServiceAccount(ctx, admin, key, app.ServiceAccount{Name: "ERP", Roles: []string{"clerk"}}, 10)
		must(err)
		return sa.Secret
	}
	secret, other := account("alpha"), account("beta")
	do := func(method, path, secret string, body, into any) int {
		t.Helper()
		b, _ := json.Marshal(body)
		r := httptest.NewRequest(method, path, strings.NewReader(string(b)))
		r.Header.Set("Content-Type", "application/json")
		if strings.HasPrefix(secret, "user:") {
			r.Header.Set("X-User", secret[5:])
		} else {
			r.Header.Set("Authorization", "Bearer "+secret)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if into != nil {
			if err := json.Unmarshal(w.Body.Bytes(), into); err != nil {
				t.Fatalf("%s %s: %d %.300s", method, path, w.Code, w.Body)
			}
		}
		return w.Code
	}
	var doc struct {
		Servers []struct{ URL string }
		Paths   map[string]map[string]json.RawMessage
	}
	const at = "/api/apps/alpha/openapi.json"
	var raw map[string]any
	if c := do("GET", at, secret, nil, &raw); c != http.StatusOK {
		t.Fatalf("a system reads its own description: %d %v", c, raw)
	}
	if c := do("GET", at, secret, nil, &doc); c != http.StatusOK {
		t.Fatalf("a system reads its own description: %d", c)
	}
	for _, x := range [][2]string{{at, other}, {"/api/apps/beta/openapi.json", secret}, {at + "?draft=1", secret}, {"/api/apps/alpha", secret}, {at, "user:nobody"}} {
		if c := do("GET", x[0], x[1], nil, nil); c != http.StatusForbidden {
			t.Fatalf("%s by %.12s…: %d", x[0], x[1], c)
		}
	}
	_, base, _ := strings.Cut(strings.TrimPrefix(strings.TrimPrefix(doc.Servers[0].URL, "http://"), "https://"), "/")
	base = "/" + base
	example := func(path string) map[string]any {
		var op struct {
			RequestBody struct {
				Content map[string]struct {
					Examples map[string]struct{ Value map[string]any }
				}
			}
		}
		must(json.Unmarshal(doc.Paths[path]["post"], &op))
		for _, e := range op.RequestBody.Content["application/json"].Examples {
			return e.Value
		}
		t.Fatalf("no example for %s", path)
		return nil
	}
	var kase struct{ ID string }
	if c := do("POST", base+"/cases", secret, example("/cases"), &kase); c != http.StatusOK || kase.ID == "" {
		t.Fatalf("opening a case as the document says: %d", c)
	}
	var page struct{ Work []struct{ ID, Node string } }
	do("GET", base+"/cases/"+kase.ID, secret, nil, &page)
	if len(page.Work) != 1 {
		t.Fatalf("the work of the case: %+v", page)
	}
	done := base + "/work/" + page.Work[0].ID + "/complete"
	for _, bad := range []map[string]any{{}, {"subject": "abc", "amount": 1}, {"subject": "long enough", "amount": 101}, {"subject": 12345, "amount": 1}, {"subject": "long enough", "amount": "many"}} {
		var e struct{ Error string }
		if c := do("POST", done, secret, bad, &e); c != http.StatusBadRequest || e.Error == "" {
			t.Fatalf("%v: %d %s", bad, c, e.Error)
		}
	}
	if c := do("POST", done, other, example("/work/{id}/complete"), nil); c == http.StatusOK {
		t.Fatal("the system of another app finished the step")
	}
	if c := do("POST", done, secret, example("/work/{id}/complete"), nil); c != http.StatusOK {
		t.Fatalf("the step as the document says: %d", c)
	}
	// every call of the document is a route of the server for this system
	for path, item := range doc.Paths {
		for method := range item {
			if method == "parameters" || strings.HasPrefix(path, "/inbound/") {
				continue
			}
			p := strings.NewReplacer("{id}", "nothing").Replace(path)
			r := httptest.NewRequest(strings.ToUpper(method), base+p, strings.NewReader("{}"))
			r.Header.Set("Authorization", "Bearer "+secret)
			w := httptest.NewRecorder()
			h.ServeHTTP(w, r)
			if w.Code == http.StatusMethodNotAllowed || w.Code == http.StatusForbidden || !strings.Contains(w.Header().Get("Content-Type"), "json") {
				t.Errorf("%s %s: %d %.100s", method, path, w.Code, w.Body)
			}
		}
	}
}
