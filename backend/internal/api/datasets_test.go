package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/app"
	"github.com/EnterpriseX-Platform/Case-Management/backend/internal/store"
	"github.com/EnterpriseX-Platform/Case-Management/backend/pkg/engine"
)

// What Excel and Power BI do: ask, are asked for the secret, read the service,
// the description and the rows.
func TestODataOverHTTP(t *testing.T) {
	svc := app.New(store.NewMemory(), nil, []byte("secret"))
	h := (&Server{S: svc, PublicURL: "https://x.example"}).Handler()
	ctx := t.Context()
	if err := svc.S.PutProcess(ctx, &store.ProcessDef{Key: "p", Name: "P"}); err != nil {
		t.Fatal(err)
	}
	if err := svc.S.PutVersion(ctx, &store.Version{ID: "p-1", ProcessKey: "p", No: 1, Status: store.Published, Model: &store.CaseModel{Data: []store.DataField{{Key: "n", Label: "N", Type: "number"}}}}); err != nil {
		t.Fatal(err)
	}
	c := store.AppContent{Name: store.Text{Th: "alpha"}, Roles: []store.AppRole{{Key: "clerk", Name: store.Text{Th: "clerk"}}},
		Parts:    []store.AppPart{{Process: "p", VersionID: "p-1", Rules: []store.AppPartRule{{Role: "clerk", See: "all"}}}},
		Datasets: []store.Dataset{{Key: "sets", Name: "S", Process: "p", Columns: []store.DatasetColumn{{Field: "title", Label: "Title"}, {Field: "data.n", Label: "N"}}}}}
	if err := svc.S.PutApp(ctx, &store.App{Key: "alpha", Status: "live", Live: 1, Last: 1, Draft: c}); err != nil {
		t.Fatal(err)
	}
	if err := svc.S.PutAppRelease(ctx, &store.AppRelease{App: "alpha", No: 1, Status: "live", Content: c}); err != nil {
		t.Fatal(err)
	}
	for i, title := range []string{"=1+1", "b", "c"} {
		at := time.Now().Add(time.Duration(i) * time.Minute)
		if err := svc.S.PutCase(ctx, &store.Case{ID: title, Title: title, ProcessKey: "p", VersionID: "p-1", App: "alpha", Status: "running", CreatedAt: at, UpdatedAt: at, Instance: &engine.Instance{ID: title, Vars: map[string]any{"n": float64(i)}}}); err != nil {
			t.Fatal(err)
		}
	}
	sa, err := svc.AddServiceAccount(ctx, app.SystemActor("seed", app.RoleAdmin, app.RoleDesigner), "alpha", app.ServiceAccount{Name: "BI", Roles: []string{"clerk"}}, 10)
	if err != nil {
		t.Fatal(err)
	}
	get := func(path, pw string) *httptest.ResponseRecorder {
		r := httptest.NewRequest("GET", path, nil)
		if pw != "" {
			r.SetBasicAuth("excel", pw)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}
	for _, pw := range []string{"", "wrong"} {
		if w := get("/api/odata/", pw); pw != "" && (w.Code != 401 || !strings.HasPrefix(w.Header().Get("WWW-Authenticate"), "Basic")) {
			t.Fatalf("%q: %d %v", pw, w.Code, w.Header())
		} else if w.Code == 200 {
			t.Fatal("open without a secret")
		}
	}
	if w := get("/api/cases", sa.Secret); w.Code == 200 && strings.Contains(w.Body.String(), "p-1") {
		t.Fatal("the password opens more than data sets")
	}
	if w := get("/api/odata", sa.Secret); w.Code != 200 || !strings.Contains(w.Body.String(), `"url":"sets"`) || !strings.Contains(w.Body.String(), `https://x.example/api/odata/$metadata`) {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	if w := get("/api/odata/$metadata", sa.Secret); w.Code != 200 || !strings.Contains(w.Body.String(), `<Property Name="N" Type="Edm.Double"`) || w.Header().Get("OData-Version") != "4.0" {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	var out struct {
		Count int              `json:"@odata.count"`
		Value []map[string]any `json:"value"`
	}
	w := get("/api/odata/sets?$filter=N%20ge%201&$orderby=N&$select=Title,N&$count=true&$top=1", sa.Secret)
	if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil || out.Count != 2 || len(out.Value) != 1 || out.Value[0]["Title"] != "b" || len(out.Value[0]) != 2 {
		t.Fatalf("%s %v", w.Body, err)
	}
	if w := get("/api/odata/sets('b')", sa.Secret); w.Code != 200 || !strings.Contains(w.Body.String(), `"N":1`) {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	if w := get("/api/odata/sets/$count", sa.Secret); w.Body.String() != "3" {
		t.Fatalf("%s", w.Body)
	}
	if w := get("/api/odata/sets?$apply=x", sa.Secret); w.Code != 400 || !strings.Contains(w.Body.String(), `"message"`) {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	if w := get("/api/data/sets.csv", sa.Secret); w.Code != 200 || !strings.Contains(w.Body.String(), "'=1+1") {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	if w := get("/api/data/none.json", sa.Secret); w.Code != http.StatusNotFound {
		t.Fatalf("%d", w.Code)
	}
	if w := get("/api/public/data", ""); w.Code != 200 || strings.TrimSpace(w.Body.String()) != "[]" {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	if w := get("/api/public/data/alpha/sets.csv", ""); w.Code != http.StatusNotFound {
		t.Fatalf("%d", w.Code)
	}
}
